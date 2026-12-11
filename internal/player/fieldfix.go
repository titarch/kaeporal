package player

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// zootr's Met Zelda (v0.17.0 to v0.33.0 at least) puts Goto_HyruleCastle at Complete, so the field's first-arrival
// event never runs, unless the field's cutscenes are skipped: no clock, no field music, the first-visit sky. A vanilla
// quest reaches Complete only after that event, so with Complete each repair below is a no-op unless the event was
// skipped.
const questNode = "state:Step_Goto_HyruleCastle"

type fieldRepair struct {
	name, node, stuck string
	steps             [][]string
	// undo runs when a step fails, so the next poll tries again
	undo []string
}

var fieldRepairs = []fieldRepair{
	{
		// BGMGeneralParam: no field music from Saria's farewell (Dm_Kokiri_0155) until this flag
		// zootr's `clock` sets ArriveEntrance at new game, so the clock's own repair never runs: start it here too
		name: "music", node: "state:HavePlayedEvent.Dm_HrlField_0000", stuck: "false",
		steps: [][]string{
			{"set", "HavePlayedEvent.Dm_HrlField_0005", "true"},
			{"set", "HavePlayedEvent.Dm_HrlField_0010", "true"},
			{"set", "HyruleField_ArriveEntrance", "true"},
			{"dev", "time", "7"},
			{"set", "HavePlayedEvent.Dm_HrlField_0000", "true"},
		},
	},
	{
		// Saria's farewell sets it again after this repair, so it is not one-shot
		name: "sky", node: "state:HyruleField_ChangeENV", stuck: "true",
		steps: [][]string{{"set", "HyruleField_ChangeENV", "false"}},
	},
	{
		// the flag alone left the clock stopped: it starts at a set-time call made after the flag
		name: "clock", node: "state:HyruleField_ArriveEntrance", stuck: "false",
		steps: [][]string{
			{"set", "HyruleField_ArriveEntrance", "true"},
			{"dev", "time", "7"},
		},
		undo: []string{"set", "HyruleField_ArriveEntrance", "false"},
	},
	{
		// the forest's first arrival sets it, and a zootr start skips that: without it every map page says
		// "Unavailable right now"
		name: "map", node: "state:IsVisitLocation.KokiriForest", stuck: "false",
		steps: [][]string{{"set", "IsVisitLocation.KokiriForest", "true"}},
	},
	{
		// set by the field's arrival event above: without it the field's map page says "???"
		name: "field map", node: "state:IsVisitLocation.HyruleField", stuck: "false",
		steps: [][]string{{"set", "IsVisitLocation.HyruleField", "true"}},
	},
}

func fieldValues(out []byte) (map[string]string, error) {
	var v struct {
		Values []struct{ ID, Value string }
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, err
	}
	got := map[string]string{}
	for _, x := range v.Values {
		got[x.ID] = x.Value
	}
	for _, n := range fieldNodes() {
		if _, ok := got[n]; !ok {
			return nil, fmt.Errorf("no value for %s", n)
		}
	}
	return got, nil
}

func fieldNodes() []string {
	n := []string{questNode}
	for _, f := range fieldRepairs {
		n = append(n, f.node)
	}
	return n
}

// stuckRepairs: the repairs a game state needs
func stuckRepairs(v map[string]string) []fieldRepair {
	if v[questNode] != "Complete" {
		return nil
	}
	var out []fieldRepair
	for _, f := range fieldRepairs {
		if v[f.node] == f.stuck {
			out = append(out, f)
		}
	}
	return out
}

// inPlay: `zootr dev state` says a save is loaded and Link is free (the title screen has no map; dev requests need Link)
func inPlay(out []byte) bool {
	s := strings.TrimSpace(string(out))
	map_, rest, ok := strings.Cut(s, " as ")
	return ok && map_ != "" && !strings.Contains(rest, ",") && (rest == "child" || rest == "adult")
}

// fixField polls the running game for the whole session and applies the repairs it needs.
func (r *runner) fixField(ctx context.Context) {
	read := append([]string{"flagmap", "--json", "live"}, fieldNodes()...)
	last := ""
	report := func(s string) {
		if s != last {
			r.note("field fix: %s", s)
			last = s
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
		out, err := r.zootr(ctx, read...)
		var v map[string]string
		if err == nil {
			v, err = fieldValues(out)
		}
		if err != nil {
			report(fmt.Sprintf("read: %v: %s", err, bytes.TrimSpace(out)))
			continue
		}
		need := stuckRepairs(v)
		if len(need) == 0 {
			report(fmt.Sprintf("nothing to do %v", v))
			continue
		}
		if out, err := r.zootr(ctx, "dev", "state"); err != nil || !inPlay(out) {
			report(fmt.Sprintf("waiting for play (%v): %s", err, bytes.TrimSpace(out)))
			continue
		}
		for _, f := range need {
			if err := r.repair(ctx, f); err != nil {
				report(fmt.Sprintf("%s: %v", f.name, err))
				continue
			}
			r.note("field fix: %s repaired", f.name)
			last = ""
			if f.name != "sky" {
				r.say("Hyrule Field: %s fixed", f.name)
			}
		}
	}
}

func (r *runner) repair(ctx context.Context, f fieldRepair) error {
	for _, step := range f.steps {
		if out, err := r.zootr(ctx, step...); err != nil {
			if f.undo != nil {
				r.zootr(ctx, f.undo...)
			}
			return fmt.Errorf("%v: %v: %s", step, err, bytes.TrimSpace(out))
		}
	}
	return nil
}

func (r *runner) zootr(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Layout.Zootr(), args...)
	cmd.Env = r.env()
	cmd.Dir = r.Layout.Root
	return cmd.CombinedOutput()
}
