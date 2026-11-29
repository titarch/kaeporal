package player

import (
	"strings"
	"testing"
)

func TestFieldIsStuck(t *testing.T) {
	js := func(step, saria, arrival string) []byte {
		return []byte(`{"values":[{"id":"state:Step_Goto_HyruleCastle","value":"` + step +
			`"},{"id":"state:HavePlayedEvent.Dm_Kokiri_0155","value":"` + saria +
			`"},{"id":"state:HavePlayedEvent.Dm_HrlField_0000","value":"` + arrival + `"}]}`)
	}
	for _, c := range []struct {
		in   []byte
		want bool
	}{
		{js("Complete", "true", "false"), true},
		{js("Complete", "true", "true"), false},
		{js("Complete", "false", "false"), false},
		{js("Step01", "true", "false"), false},
	} {
		got, err := fieldIsStuck(c.in)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v", c.in, got, err)
		}
	}
	for _, bad := range []string{"", "not json", `{"values":[]}`} {
		if _, err := fieldIsStuck([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if last := fieldFix[len(fieldFix)-1]; !strings.HasSuffix(strings.Join(last, " "), "Dm_HrlField_0000 true") {
		t.Errorf("the arrival's flag must go last: %v", last)
	}
}
