package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	neturl "net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/sig"
)

// done is fixes-done.json: the host's once fixes this PC applied, and the highest serial it saw, for one game.
type done struct {
	Game   string `json:"game"`
	Serial int    `json:"serial"`
	IDs    []int  `json:"ids"`
}

func (l Layout) FixesDone() string { return filepath.Join(l.Root, "fixes-done.json") }
func (l Layout) Backups() string   { return filepath.Join(l.Root, "backups") }

const keepBackups = 10

// hostFile is what a checked fixes.json holds for this player.
type hostFile struct {
	room.PlayerFixes
	serial  int
	expires time.Time
}

// parseFixes checks a served fixes.json (signature line, then body) for game and player: the host's fixes and reads.
// A file for another game, out of date, or older than seen gives none and an error.
func parseFixes(data []byte, key, game, player string, seen int, now time.Time) (hostFile, error) {
	signature, body, ok := strings.Cut(string(data), "\n")
	if !ok || key == "" {
		return hostFile{}, errors.New("fixes.json: no signature line, or no key to check it")
	}
	if err := sig.Verify(key, []byte(body), signature); err != nil {
		return hostFile{}, fmt.Errorf("fixes.json: %w", err)
	}
	var x room.Fixes
	if err := json.Unmarshal([]byte(body), &x); err != nil {
		return hostFile{}, fmt.Errorf("fixes.json: %w", err)
	}
	switch err := x.Check(); {
	case err != nil:
		return hostFile{}, fmt.Errorf("fixes.json: %w", err)
	case x.Game != game:
		return hostFile{}, fmt.Errorf("fixes.json is for game %s, not %s", x.Game, game)
	case !now.Before(x.Expires):
		return hostFile{}, fmt.Errorf("fixes.json expired at %s", x.Expires.Format(time.RFC3339))
	case x.Serial < seen:
		return hostFile{}, fmt.Errorf("fixes.json serial %d is older than %d", x.Serial, seen)
	}
	return hostFile{x.Players[player], x.Serial, x.Expires}, nil
}

// due: the fixes whose conditions hold in values, once fixes already done left out. A condition on a value
// not read leaves its fix out.
func due(fixes []room.Fix, values map[string]string, doneIDs []int) []room.Fix {
	var out []room.Fix
	for _, f := range fixes {
		if f.Once && slices.Contains(doneIDs, f.ID) {
			continue
		}
		ok := true
		for _, c := range f.When {
			v, read := values[c.Name]
			ok = ok && read && v == c.Is
		}
		if ok {
			out = append(out, f)
		}
	}
	return out
}

// names: every value the fixes' conditions and the reads need, sorted, once each.
func names(fixes []room.Fix, reads []string) []string {
	seen := map[string]bool{}
	for _, f := range fixes {
		for _, c := range f.When {
			seen[c.Name] = true
		}
	}
	for _, r := range reads {
		seen[r] = true
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// liveValues decodes `zootr flagmap --json live`: each read value by name, a string's quotes taken off. A value
// zootr could not read is left out, with its error in errs.
func liveValues(out []byte) (values map[string]string, errs []string, err error) {
	var v struct {
		Values []struct{ ID, Value, Error string }
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, nil, err
	}
	values = map[string]string{}
	for _, x := range v.Values {
		n := strings.TrimPrefix(x.ID, "state:")
		if x.Error != "" {
			errs = append(errs, n+": "+x.Error)
			continue
		}
		if s, err := strconv.Unquote(x.Value); err == nil {
			x.Value = s
		}
		values[n] = x.Value
	}
	return values, errs, nil
}

// readValues reads names from the running game.
func (r *runner) readValues(ctx context.Context, ns []string) (map[string]string, []string, error) {
	if len(ns) == 0 {
		return map[string]string{}, nil, nil
	}
	args := []string{"flagmap", "--json", "live"}
	for _, n := range ns {
		args = append(args, "state:"+n)
	}
	out, err := r.zootr(ctx, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("%v: %s", err, bytes.TrimSpace(out))
	}
	return liveValues(out)
}

// These symptoms warrant a check against the server. They never authorize a grant or quest change.
var questReads = []string{
	"HavePlayedEvent.Dm_Goron_0025", "HavePlayedEvent.Dm_Goron_0030", "Step_Get_StoneOfFire",
	"HavePlayedEvent.Dm_Zora_0000", "HavePlayedEvent.Dm_Zora_0010", "MiniGame_Diving_Cleared", "Step_Get_StoneOfWater",
}

func questWarnings(v map[string]string) []string {
	var warnings []string
	if v["Step_Get_StoneOfFire"] == "Complete" && v["HavePlayedEvent.Dm_Goron_0025"] == "true" && v["HavePlayedEvent.Dm_Goron_0030"] == "false" {
		warnings = append(warnings, "Darunia danced without the reward scene. Check GC Darunias Joy on the server.")
	}
	if v["Step_Get_StoneOfWater"] == "Step05" && v["MiniGame_Diving_Cleared"] == "true" && v["HavePlayedEvent.Dm_Zora_0000"] == "true" && v["HavePlayedEvent.Dm_Zora_0010"] == "true" {
		warnings = append(warnings, "King Zora may be blocking the passage again after diving. Check the passage before any repair.")
	}
	return warnings
}

// fixes is the session's fix loop (docs/host-fixes.md): every 15 s it reads the host's signed fixes (with the
// player's yes), applies the built-in rules and the host's fixes whose conditions hold, and every 30 s sends a status
// (with the player's yes to logs).
func (r *runner) fixes(ctx context.Context, game string) {
	l := r.Layout
	var d done
	if readJSON(l.FixesDone(), &d) != nil || d.Game != game {
		d = done{Game: game, Serial: d.Serial} // (the serial never goes down, even across games: no replay of an old game's file)
	}
	var host hostFile
	var copies saveCopies
	last := ""
	report := func(s string) {
		if s != last {
			r.note("fixes: %s", s)
			last = s
		}
	}
	st := status{Version: r.Options.Version}
	for tick := 0; ; tick++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
		st.Errors = nil
		now := time.Now()
		if r.hostFixes {
			if h, err := r.fetchFixes(ctx, game, d.Serial); err != nil {
				st.Errors = append(st.Errors, err.Error())
			} else if h.serial > 0 {
				host = h
				if h.serial != d.Serial {
					d.Serial = h.serial
					if err := writeJSON(l.FixesDone(), d); err != nil {
						r.note("fixes: %v", err)
					}
				}
			}
		}
		if !now.Before(host.expires) {
			host = hostFile{} // (also a file kept from an earlier tick: it stops at its date)
		}
		state, stateErr := r.zootr(ctx, "dev", "state")
		if stateErr != nil {
			report(fmt.Sprintf("state: %v: %s", stateErr, state))
			state = nil
		}
		st.State = strings.TrimSpace(string(state))
		all := append(append([]room.Fix(nil), builtinFixes...), host.Fixes...)
		visit, hasVisit := visitFix(state)
		if hasVisit {
			all = append(all, visit)
		}
		reads := host.Reads
		monitorQuests := r.splitCLI && r.hostFixes && r.sendStatus && inPlay(state)
		if monitorQuests {
			reads = append(slices.Clone(reads), questReads...)
		}
		values, errs, err := r.readValues(ctx, names(all, reads))
		if monitorQuests && err == nil {
			st.Errors = append(st.Errors, questWarnings(values)...)
		}
		for _, e := range errs {
			// (an area with no visit flag: nothing to set)
			if !hasVisit || !strings.HasPrefix(e, visit.When[0].Name+":") {
				st.Errors = append(st.Errors, e)
			}
		}
		if err != nil {
			report(fmt.Sprintf("read: %v", err))
			st.Errors = append(st.Errors, "read: "+err.Error())
		}
		if need := due(all, values, d.IDs); len(need) > 0 && err == nil {
			if !inPlay(state) {
				report("waiting for play: " + st.State)
			} else {
				shown := map[string]bool{}
				for _, f := range need {
					if f.ID > 0 && !copies.ready(r, filepath.Join(l.Saves(), "save"), l.Backups(), now) {
						break
					}
					record := func() bool {
						d.IDs = append(d.IDs, f.ID)
						if err := writeJSON(l.FixesDone(), d); err != nil {
							r.note("fix %d: not saved as done: %v", f.ID, err)
							d.IDs = d.IDs[:len(d.IDs)-1]
							return false
						}
						return true
					}
					// a give or teleport cut short must not run twice: done first, at most once. So only with Link free
					// right now: an earlier fix's teleport plays a scene, and zootr then refuses the give.
					early := f.Once && f.ID > 0 && atMostOnce(f)
					if early {
						if now, err := r.zootr(ctx, "dev", "state"); err != nil || !inPlay(now) {
							break
						}
						if !record() {
							st.Errors = append(st.Errors, fmt.Sprintf("fix %d deferred until it can be recorded", f.ID))
							break
						}
					}
					if err := r.apply(ctx, f); err != nil {
						report(fmt.Sprintf("fix %d: %v", f.ID, err))
						st.Errors = append(st.Errors, fmt.Sprintf("fix %d: %v", f.ID, err))
						if early {
							r.say("the host's fix %d failed and will not run again: tell the host", f.ID)
						}
						continue
					}
					last = ""
					r.note("fixes: fix %d applied (%s)", f.ID, f.Note)
					st.Applied = append(st.Applied, fmt.Sprintf("%s fix %d %s", now.Format(time.TimeOnly), f.ID, f.Note))
					if len(st.Applied) > statusLines {
						st.Applied = st.Applied[len(st.Applied)-statusLines:]
					}
					if f.Once && f.ID > 0 && !early {
						record()
					}
					if f.Note != "" && !shown[f.Note] {
						shown[f.Note] = true
						r.say("fixed: %s", f.Note)
					}
					if slices.ContainsFunc(f.Do, func(s room.Step) bool { return s.Op == "teleport" }) {
						break // (the next fixes wait for the arrival: next round)
					}
				}
			}
		}
		if tick%2 == 1 && r.sendStatus {
			st.Values = map[string]string{}
			for _, n := range host.Reads {
				st.Values[n] = values[n]
			}
			here, _ := r.zootr(ctx, "dev", "here")
			st.Here = strings.TrimSpace(string(here))
			st.Log = tail(r.log.Name(), host.Log)
			r.postStatus(ctx, st)
		}
	}
}

// fetchFixes: a 404 (nothing published yet) gives an empty file, serial 0.
func (r *runner) fetchFixes(ctx context.Context, game string, seen int) (hostFile, error) {
	i := r.invite
	b, err := fetch.Get(ctx, strings.TrimRight(i.Files, "/")+"/fixes.json", basicAuth(i), 4<<20)
	if err != nil {
		var nf *fetch.StatusError
		if errors.As(err, &nf) && nf.Code == 404 {
			return hostFile{}, nil
		}
		return hostFile{}, fmt.Errorf("fixes.json: %w", err)
	}
	return parseFixes(b, r.PublicKey, game, i.Player, seen, time.Now())
}

func atMostOnce(f room.Fix) bool {
	return slices.ContainsFunc(f.Do, func(s room.Step) bool { return s.Op == "give" || s.Op == "teleport" })
}

// apply runs f's steps through zootr. `--` before the values: a value is never a flag.
func (r *runner) apply(ctx context.Context, f room.Fix) error {
	for _, s := range f.Do {
		var args []string
		switch s.Op {
		case "set":
			args = []string{"set", "--", s.Name, s.Value}
		case "give":
			args = []string{"give", "--", s.Item}
			if s.Count > 0 {
				args = append(args, strconv.Itoa(s.Count))
			}
		case "time":
			args = []string{"dev", "time", "--", s.Value}
		case "teleport":
			args = []string{"dev", "teleport", "--", s.Value}
		default:
			return fmt.Errorf("unknown step %q", s.Op)
		}
		if out, err := r.zootr(ctx, args...); err != nil {
			return fmt.Errorf("%v: %v: %s", args, err, bytes.TrimSpace(out))
		}
	}
	return nil
}

// saveCopies: one save copy before the session's first host fix. A failed copy (Windows: the game holds a file) waits
// copyWait. Never apply host changes without a recoverable save.
type saveCopies struct {
	done  bool
	fails int
	next  time.Time
}

const (
	copyWait  = 2 * time.Minute
	warnAfter = 3
)

// ready says whether host fixes may run now, making the copy first when one is due.
func (c *saveCopies) ready(r *runner, save, backups string, now time.Time) bool {
	if c.done {
		return true
	}
	if now.Before(c.next) {
		return false
	}
	err := backup(save, backups, now)
	if err == nil {
		c.done = true
		return true
	}
	c.fails++
	r.note("fixes: save copy %d failed: %v", c.fails, err)
	if c.fails == warnAfter {
		r.say("host fixes paused until a save can be backed up (%v)", err)
	}
	c.next = now.Add(copyWait)
	return false
}

// backup copies save to backups/<time>/ through <time>.tmp, so a failed copy leaves no folder that counts. After a
// success it keeps the newest keepBackups copies.
func backup(save, backups string, now time.Time) error {
	name := now.UTC().Format("20060102-150405")
	dst, tmp := filepath.Join(backups, name), filepath.Join(backups, name+".tmp")
	os.RemoveAll(tmp)
	copiedProgress := false
	err := filepath.WalkDir(save, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(save, p)
		out := filepath.Join(tmp, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		if !d.Type().IsRegular() || strings.HasSuffix(p, ".lock") {
			return nil
		}
		if err := copyFile(p, out); err != nil {
			return err
		}
		if d.Name() == "progress.sav" {
			info, err := os.Stat(out)
			if err != nil {
				return err
			}
			copiedProgress = copiedProgress || info.Size() > 0
		}
		return nil
	})
	if err == nil && !copiedProgress {
		err = errors.New("no saved progress yet")
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}
	var kept []string
	old, _ := os.ReadDir(backups)
	for _, e := range old {
		if e.IsDir() && !strings.HasSuffix(e.Name(), ".tmp") {
			kept = append(kept, e.Name())
		}
	}
	for len(kept) > keepBackups {
		os.RemoveAll(filepath.Join(backups, kept[0]))
		kept = kept[1:]
	}
	return nil
}

// status is what the host's `just peek` shows (docs/host-fixes.md, "Live status").
type status struct {
	Version string            `json:"version"`
	Time    time.Time         `json:"time"`
	State   string            `json:"state"`
	Here    string            `json:"here,omitempty"`
	Values  map[string]string `json:"values,omitempty"`
	Lines   []string          `json:"lines"`
	Applied []string          `json:"applied,omitempty"`
	Errors  []string          `json:"errors,omitempty"`
	Log     []string          `json:"log,omitempty"`
}

// tail: the last n lines of the file at path (n at most room.MaxLogLines), read from its last 256 KB.
func tail(path string, n int) []string {
	if n <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const window = 256 << 10
	if st, err := f.Stat(); err == nil && st.Size() > window {
		f.Seek(st.Size()-window, io.SeekStart)
	}
	b, _ := io.ReadAll(f)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	return lines[max(0, len(lines)-min(n, room.MaxLogLines)):]
}

const statusLines = 30

func (r *runner) postStatus(ctx context.Context, st status) {
	st.Time = time.Now().UTC().Truncate(time.Second)
	r.mu.Lock()
	n := r.notes[max(0, len(r.notes)-statusLines):]
	st.Lines = append([]string(nil), n...)
	r.mu.Unlock()
	if len(st.Applied) > statusLines {
		st.Applied = st.Applied[len(st.Applied)-statusLines:]
	}
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	i := r.invite
	url := strings.TrimRight(i.Files, "/") + "/status/" + neturl.PathEscape(i.Player)
	pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := fetch.Post(pctx, url, basicAuth(i), Redact(b)); err != nil {
		r.note("status: %v", err)
	}
}
