package player

import (
	"slices"
	"testing"

	"github.com/titarch/kaeporal/internal/room"
)

func TestFieldRules(t *testing.T) {
	ok := map[string]string{"Step_Goto_HyruleCastle": "Complete", "HavePlayedEvent.Dm_HrlField_0000": "true",
		"HyruleField_ChangeENV": "false", "HyruleField_ArriveEntrance": "true",
		"IsVisitLocation.KokiriForest": "true", "IsVisitLocation.HyruleField": "true"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range ok {
			m[a] = b
		}
		m[k] = v
		return m
	}
	ids := func(fs []room.Fix) (out []int) {
		for _, f := range fs {
			out = append(out, f.ID)
		}
		return out
	}
	for _, c := range []struct {
		v    map[string]string
		want []int
	}{
		{ok, nil},
		{with("HavePlayedEvent.Dm_HrlField_0000", "false"), []int{-1}},
		{with("HyruleField_ChangeENV", "true"), []int{-2}},
		{with("IsVisitLocation.KokiriForest", "false"), []int{-4}},
		{with("Step_Goto_HyruleCastle", "Step01"), nil},
		{map[string]string{"Step_Goto_HyruleCastle": "Complete"}, nil}, // (values not read: no repair)
	} {
		if got := ids(due(builtinFixes, c.v, nil)); !slices.Equal(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.v, got, c.want)
		}
	}
	for _, f := range builtinFixes {
		if f.Once || f.ID >= 0 {
			t.Errorf("built-in %d: a rule with an id below 0", f.ID)
		}
		g := f
		g.ID = -f.ID
		if err := g.Check(); err != nil {
			t.Errorf("built-in %d: %v", f.ID, err)
		}
	}
	music := builtinFixes[0].Do[len(builtinFixes[0].Do)-1].Name
	if music != "HavePlayedEvent.Dm_HrlField_0000" {
		t.Errorf("the music repair's polled flag must go last: %s", music)
	}
}

func TestInPlay(t *testing.T) {
	for in, want := range map[string]bool{
		"HyruleField_Child as child\n": true,
		"KokiriForest as adult":        true,
		"HyruleField_Adult as adult\nrescues: 0, last good arrival HyruleField_Adult/X": true,
		"Market as child, event playing\nrescues: 0":                                    false,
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

func TestVisitFix(t *testing.T) {
	for state, want := range map[string]string{
		"InsideJabuJabuBelly as child\nrescues: 0":    "IsVisitLocation.InsideJabuJabuBelly",
		"HyruleField_Adult as adult":                  "IsVisitLocation.HyruleField",
		"KokiriForest_Child as child":                 "IsVisitLocation.KokiriForest",
		"InsideJabuJabuBelly as child, event playing": "",
		"Title": "",
	} {
		f, ok := visitFix([]byte(state))
		if got := ""; ok {
			got = f.Do[0].Name
			if got != want || f.When[0].Name != want || f.Once || f.ID >= 0 {
				t.Errorf("%q: %+v", state, f)
			}
		} else if want != "" {
			t.Errorf("%q: no rule, want %s", state, want)
		}
	}
}
