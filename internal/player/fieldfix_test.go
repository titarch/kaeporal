package player

import (
	"strings"
	"testing"
)

func TestStuckRepairs(t *testing.T) {
	js := func(step, arrival, env, entrance string) []byte {
		return []byte(`{"values":[{"id":"state:Step_Goto_HyruleCastle","value":"` + step +
			`"},{"id":"state:HavePlayedEvent.Dm_HrlField_0000","value":"` + arrival +
			`"},{"id":"state:HyruleField_ChangeENV","value":"` + env +
			`"},{"id":"state:HyruleField_ArriveEntrance","value":"` + entrance + `"}]}`)
	}
	for _, c := range []struct {
		in   []byte
		want string
	}{
		{js("Complete", "false", "true", "false"), "music sky clock"},
		{js("Complete", "true", "false", "false"), "clock"},
		{js("Complete", "true", "true", "true"), "sky"},
		{js("Complete", "true", "false", "true"), ""},
		{js("Step01", "false", "true", "false"), ""},
	} {
		v, err := fieldValues(c.in)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range stuckRepairs(v) {
			names = append(names, f.name)
		}
		if got := strings.Join(names, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "not json", `{"values":[]}`} {
		if _, err := fieldValues([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestRepairOrder(t *testing.T) {
	for _, f := range fieldRepairs {
		last := strings.Join(f.steps[len(f.steps)-1], " ")
		switch f.name {
		case "music":
			if last != "set HavePlayedEvent.Dm_HrlField_0000 true" {
				t.Errorf("music: the polled flag must go last: %s", last)
			}
		case "clock":
			if !strings.HasPrefix(strings.Join(f.steps[0], " "), "set HyruleField_ArriveEntrance true") || f.undo == nil {
				t.Errorf("clock: the flag goes before the time call, with an undo: %v", f.steps)
			}
		}
	}
}

func TestInPlay(t *testing.T) {
	for in, want := range map[string]bool{
		"HyruleField_Child as child\n":        true,
		"KokiriForest as adult":               true,
		" as child":                           false,
		"HyruleField_Child as child, loading": false,
		"Market as child, event playing":      false,
		"Error: can't reach the game":         false,
		"":                                    false,
	} {
		if inPlay([]byte(in)) != want {
			t.Errorf("%q: want %v", in, want)
		}
	}
}
