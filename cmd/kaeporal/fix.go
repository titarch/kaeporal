package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/manifest"
	"github.com/titarch/kaeporal/internal/room"
	"github.com/titarch/kaeporal/internal/sig"
)

const fixUsage = `kaeporal fix [-public DIR] [-store FILE] [-key FILE] PLAYER ACTION
  once STEP... [when NAME=VALUE]... [note TEXT...]  a fix applied one time
  rule STEP... when NAME=VALUE... [note TEXT...]    a fix applied each time its conditions hold (set and time only)
  give ITEM [COUNT] [note TEXT...]                  an item, one time
  off ID                                            remove a fix (an applied once fix stays applied)
  read NAME...                                      values for PLAYER's status
  log N                                             the newest N log lines in PLAYER's status (0 to 500)
  list                                              PLAYER's fixes and reads
  publish                                           sign again: a new serial and expiry
STEP: set NAME VALUE | give ITEM [COUNT] | time HOUR | teleport MAP/SPOT`

// fixCmd edits the host's store of fixes and publishes it signed as public/fixes.json (docs/host-fixes.md).
func fixCmd(args []string) error {
	fl := flag.NewFlagSet("fix", flag.ExitOnError)
	public := fl.String("public", "host/room/public", "folder that serve shares")
	store := fl.String("store", "host/room/fixes.json", "the host's unsigned fixes")
	key := fl.String("key", defaultKey(), "private key file (the one of versions.json)")
	fl.Usage = func() { fmt.Fprintln(os.Stderr, fixUsage) }
	fl.Parse(args)
	if fl.NArg() < 2 {
		return errors.New(fixUsage)
	}
	player, words := fl.Arg(0), fl.Args()[1:]
	x, err := room.LoadFixes(*store, *public, player)
	if err != nil {
		return err
	}
	switch words[0] {
	case "list":
		b, _ := json.MarshalIndent(x.Players[player], "", "  ")
		fmt.Printf("game %s, serial %d, expires %s\n%s\n", x.Game, x.Serial, x.Expires.Format(time.RFC3339), b)
		return nil
	case "read":
		if err := x.AddReads(player, words[1:]); err != nil {
			return err
		}
	case "off", "log":
		if len(words) != 2 {
			return errors.New(fixUsage)
		}
		n, err := strconv.Atoi(words[1])
		if err != nil {
			return fmt.Errorf("%s %s: a number", words[0], words[1])
		}
		if words[0] == "off" {
			if err := x.Off(player, n); err != nil {
				return err
			}
		} else {
			pf := x.Players[player]
			pf.Log = n
			x.Players[player] = pf
		}
	case "publish":
	default:
		f, err := parseFix(words)
		if err != nil {
			return err
		}
		if f, err = x.AddFix(player, f); err != nil {
			return err
		}
		fmt.Printf("fix %d for %s\n", f.ID, player)
	}
	x.Stamp(time.Now())
	if err := x.Check(); err != nil {
		return err
	}
	if err := room.WriteFixes(*store, x); err != nil {
		return err
	}
	body, err := json.Marshal(x)
	if err != nil {
		return err
	}
	s, err := sig.Sign(*key, body)
	if err != nil {
		return err
	}
	out := filepath.Join(*public, "fixes.json")
	if err := os.WriteFile(out+".tmp", manifest.Signed(s, body), 0o644); err != nil {
		return err
	}
	if err := os.Rename(out+".tmp", out); err != nil {
		return err
	}
	fmt.Printf("published %s: serial %d, expires %s\n", out, x.Serial, x.Expires.Format(time.RFC3339))
	return nil
}

// parseFix reads `once|rule set N V ... when N=V ... note TEXT` or `give ITEM [COUNT] note TEXT` (no id yet).
func parseFix(w []string) (room.Fix, error) {
	var f room.Fix
	switch w[0] {
	case "once", "give":
		f.Once = true
	case "rule":
	default:
		return f, fmt.Errorf("unknown action %q\n%s", w[0], fixUsage)
	}
	if w[0] != "give" {
		w = w[1:]
	}
	for len(w) > 0 {
		switch w[0] {
		case "set":
			if len(w) < 3 {
				return f, errors.New("set NAME VALUE")
			}
			f.Do = append(f.Do, room.Step{Op: "set", Name: w[1], Value: w[2]})
			w = w[3:]
		case "give":
			if len(w) < 2 {
				return f, errors.New("give ITEM [COUNT]")
			}
			s := room.Step{Op: "give", Item: w[1]}
			w = w[2:]
			if len(w) > 0 {
				if n, err := strconv.Atoi(w[0]); err == nil {
					s.Count, w = n, w[1:]
				}
			}
			f.Do = append(f.Do, s)
		case "time", "teleport":
			if len(w) < 2 {
				return f, fmt.Errorf("%s needs a value", w[0])
			}
			f.Do = append(f.Do, room.Step{Op: w[0], Value: w[1]})
			w = w[2:]
		case "when":
			if len(w) < 2 {
				return f, errors.New("when NAME=VALUE")
			}
			n, v, ok := strings.Cut(w[1], "=")
			if !ok {
				return f, fmt.Errorf("when %s: NAME=VALUE", w[1])
			}
			f.When = append(f.When, room.Cond{Name: n, Is: v})
			w = w[2:]
		case "note":
			f.Note, w = strings.Join(w[1:], " "), nil
		default:
			return f, fmt.Errorf("unknown word %q\n%s", w[0], fixUsage)
		}
	}
	if !f.Once && len(f.When) == 0 {
		return f, errors.New("a rule needs a when: it applies each time its conditions hold")
	}
	return f, nil
}
