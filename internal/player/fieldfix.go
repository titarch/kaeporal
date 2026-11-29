package player

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

// zootr's Met Zelda (v0.17.0) skips the field's first-arrival event: no clock, no field music, no owl.
// The state below cannot occur in a vanilla quest order, so the fix is a no-op once zootr fixes it.
var fieldStuck = []struct{ node, value string }{
	{"state:Step_Goto_HyruleCastle", "Complete"},
	{"state:HavePlayedEvent.Dm_Kokiri_0155", "true"},
	{"state:HavePlayedEvent.Dm_HrlField_0000", "false"},
}

// What the arrival event leaves. Dm_HrlField_0000 last: it ends the stuck state, so a failed step retries.
var fieldFix = [][]string{
	{"set", "HyruleField_ArriveEntrance", "true"},
	{"set", "HyruleField_ChangeENV", "false"},
	{"set", "HavePlayedEvent.Dm_HrlField_0005", "true"},
	{"set", "HavePlayedEvent.Dm_HrlField_0010", "true"},
	// the clock starts only after a set-time call
	{"dev", "time", "7"},
	{"set", "HavePlayedEvent.Dm_HrlField_0000", "true"},
}

func fieldIsStuck(out []byte) (bool, error) {
	var v struct {
		Values []struct{ ID, Value string }
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return false, err
	}
	got := map[string]string{}
	for _, x := range v.Values {
		got[x.ID] = x.Value
	}
	for _, s := range fieldStuck {
		val, ok := got[s.node]
		if !ok {
			return false, fmt.Errorf("no value for %s", s.node)
		}
		if val != s.value {
			return false, nil
		}
	}
	return true, nil
}

// fixField polls the running game and applies fieldFix once the stuck state shows.
func (r *runner) fixField(ctx context.Context) {
	args := []string{"flagmap", "--json", "live"}
	for _, s := range fieldStuck {
		args = append(args, s.node)
	}
	lastErr := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
		out, err := r.zootr(ctx, args...)
		stuck := false
		if err == nil {
			stuck, err = fieldIsStuck(out)
		}
		if err != nil {
			if e := err.Error(); e != lastErr {
				fmt.Fprintf(r.log, "field fix: read: %v: %s\n", err, bytes.TrimSpace(out))
				lastErr = e
			}
			continue
		}
		lastErr = ""
		if !stuck {
			continue
		}
		fmt.Fprintln(r.log, "field fix: Met Zelda skipped the field's arrival, applying its flags")
		ok := true
		for _, step := range fieldFix {
			if out, err := r.zootr(ctx, step...); err != nil {
				fmt.Fprintf(r.log, "field fix: %v: %v: %s\n", step, err, bytes.TrimSpace(out))
				ok = false
				break
			}
		}
		if ok {
			r.say("Hyrule Field fixed (clock and music): go out of the field and in again")
			return
		}
	}
}

func (r *runner) zootr(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.Layout.Zootr(), args...)
	cmd.Env = r.env()
	cmd.Dir = r.Layout.Root
	return cmd.CombinedOutput()
}
