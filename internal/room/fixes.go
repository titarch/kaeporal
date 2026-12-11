package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Fixes is fixes.json (docs/host-fixes.md): what the host repairs in each guest's game while it runs. The host keeps it
// unsigned in its store; the files server serves it signed with the key of versions.json.
type Fixes struct {
	V       int                    `json:"v"`
	Game    string                 `json:"game"`
	Serial  int                    `json:"serial"`
	Expires time.Time              `json:"expires"`
	Players map[string]PlayerFixes `json:"players"`
}

type PlayerFixes struct {
	Fixes []Fix    `json:"fixes"`
	Reads []string `json:"reads,omitempty"`
}

// Fix: when every condition holds, do the steps. Once: one time, then recorded as done.
type Fix struct {
	ID   int    `json:"id"`
	Note string `json:"note,omitempty"`
	Once bool   `json:"once"`
	When []Cond `json:"when,omitempty"`
	Do   []Step `json:"do"`
}

type Cond struct {
	Name string `json:"name"`
	Is   string `json:"is"`
}

// Step is `set` (Name, Value) or `give` (Item, Count).
type Step struct {
	Op    string `json:"op"`
	Name  string `json:"name,omitempty"`
	Value string `json:"value,omitempty"`
	Item  string `json:"item,omitempty"`
	Count int    `json:"count,omitempty"`
}

const (
	MaxFixes  = 200
	MaxReads  = 64
	maxSteps  = 16
	maxNote   = 200
	FixesLife = 14 * 24 * time.Hour
)

var (
	// ValueName is a GameData name as zootr takes it, or a hash (#1234abcd)
	ValueName = regexp.MustCompile(`^(#[0-9a-f]{8}|[A-Za-z0-9_.]{1,128})$`)
	value     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	// ItemName is an item actor name as `zootr give` takes it (zootr items lists them)
	ItemName = regexp.MustCompile(`^(Item|Obj|TBox|Armor|Weapon)_[A-Za-z0-9_]{1,64}$`)
)

// Check refuses a fix kaeporal must not run: anything but a named value set, an item given, or plain text.
func (f Fix) Check() error {
	if f.ID <= 0 {
		return errors.New("a fix needs an id above 0")
	}
	if len(f.Note) > maxNote {
		return fmt.Errorf("fix %d: note over %d characters", f.ID, maxNote)
	}
	if len(f.Do) == 0 || len(f.Do) > maxSteps || len(f.When) > maxSteps {
		return fmt.Errorf("fix %d: 1 to %d steps and at most %d conditions", f.ID, maxSteps, maxSteps)
	}
	for _, c := range f.When {
		if !ValueName.MatchString(c.Name) || !value.MatchString(c.Is) {
			return fmt.Errorf("fix %d: bad condition %s=%s", f.ID, c.Name, c.Is)
		}
	}
	for _, s := range f.Do {
		switch s.Op {
		case "set":
			if !ValueName.MatchString(s.Name) || !value.MatchString(s.Value) || s.Item != "" || s.Count != 0 {
				return fmt.Errorf("fix %d: bad set %s=%s", f.ID, s.Name, s.Value)
			}
		case "give":
			if !ItemName.MatchString(s.Item) || s.Count < 0 || s.Count > 99 || s.Name != "" || s.Value != "" {
				return fmt.Errorf("fix %d: bad give %s", f.ID, s.Item)
			}
		default:
			return fmt.Errorf("fix %d: unknown step %q", f.ID, s.Op)
		}
	}
	return nil
}

// Check refuses a fix file with a bad fix, or more than the limits.
func (x Fixes) Check() error {
	if x.V != 1 {
		return fmt.Errorf("fixes.json version %d: update kaeporal", x.V)
	}
	for p, pf := range x.Players {
		if len(pf.Fixes) > MaxFixes || len(pf.Reads) > MaxReads {
			return fmt.Errorf("%s: over %d fixes or %d reads", p, MaxFixes, MaxReads)
		}
		ids := map[int]bool{}
		for _, f := range pf.Fixes {
			if err := f.Check(); err != nil {
				return fmt.Errorf("%s: %w", p, err)
			}
			if ids[f.ID] {
				return fmt.Errorf("%s: two fixes with id %d", p, f.ID)
			}
			ids[f.ID] = true
		}
		for _, r := range pf.Reads {
			if !ValueName.MatchString(r) {
				return fmt.Errorf("%s: bad read %q", p, r)
			}
		}
	}
	return nil
}

// LoadFixes reads the host's store of fixes for the game in public/active.json: a missing store, or one of another
// game, gives an empty one for this game. player must be a slot of that game.
func LoadFixes(store, public, player string) (Fixes, error) {
	var a Active
	b, err := os.ReadFile(filepath.Join(public, "active.json"))
	if err != nil {
		return Fixes{}, err
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return Fixes{}, fmt.Errorf("active.json: %w", err)
	}
	if _, ok := a.Slots[player]; player != "" && !ok {
		return Fixes{}, fmt.Errorf("the current game %s has no player %q", a.Game, player)
	}
	x := Fixes{V: 1, Game: a.Game, Players: map[string]PlayerFixes{}}
	if b, err := os.ReadFile(store); err == nil {
		var old Fixes
		if err := json.Unmarshal(b, &old); err != nil {
			return x, fmt.Errorf("%s: %w", store, err)
		}
		if old.Game == a.Game && old.Players != nil {
			x = old
		} else {
			x.Serial = old.Serial // (a serial never goes down, even across games)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return x, err
	}
	return x, nil
}

// AddFix gives f the next id and adds it to player's fixes.
func (x *Fixes) AddFix(player string, f Fix) (Fix, error) {
	id := 0
	for _, pf := range x.Players {
		for _, g := range pf.Fixes {
			id = max(id, g.ID)
		}
	}
	f.ID = id + 1
	if err := f.Check(); err != nil {
		return f, err
	}
	pf := x.Players[player]
	if len(pf.Fixes) >= MaxFixes {
		return f, fmt.Errorf("%s already has %d fixes", player, MaxFixes)
	}
	pf.Fixes = append(pf.Fixes, f)
	x.Players[player] = pf
	return f, nil
}

// AddReads adds names to player's reads, once each.
func (x *Fixes) AddReads(player string, names []string) error {
	pf := x.Players[player]
	for _, n := range names {
		if !ValueName.MatchString(n) {
			return fmt.Errorf("bad name %q", n)
		}
		dup := false
		for _, r := range pf.Reads {
			dup = dup || r == n
		}
		if !dup {
			pf.Reads = append(pf.Reads, n)
		}
	}
	if len(pf.Reads) > MaxReads {
		return fmt.Errorf("%s: over %d reads", player, MaxReads)
	}
	x.Players[player] = pf
	return nil
}

// Stamp readies x for a publish: the next serial, a new expiry.
func (x *Fixes) Stamp(now time.Time) {
	x.Serial++
	x.Expires = now.UTC().Add(FixesLife).Truncate(time.Second)
}

// WriteFixes writes x to path.
func WriteFixes(path string, x Fixes) error {
	data, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(data, '\n'))
}
