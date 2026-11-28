package player

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/titarch/kaeporal/internal/invite"
)

func TestDecide(t *testing.T) {
	now := State{Zootr: "z1", Longshot: "l1", Built: "l1|h1", Tree: "l1|h1", Game: "AP_1"}
	cases := []struct {
		name           string
		st             State
		z, l, stamp, g string
		built          bool
		want           Plan
	}{
		{"nothing new", now, "z1", "l1", "l1|h1", "AP_1", true, Plan{}},
		{"new game", now, "z1", "l1", "l1|h1", "AP_2", true, Plan{Slot: true, Update: true}},
		{"new longshot", now, "z1", "l2", "l2|h1", "AP_1", true, Plan{Longshot: true, Build: true}},
		{"new hotpatch set", now, "z1", "l1", "l1|h2", "AP_1", true, Plan{Build: true}},
		{"new zootr", now, "z2", "l1", "l1|h1", "AP_1", true, Plan{Zootr: true}},
		{"first start", State{}, "z1", "l1", "l1|h1", "AP_1", false, Plan{Zootr: true, Longshot: true, Slot: true, Build: true}},
		{"game folder gone", now, "z1", "l1", "l1|h1", "AP_1", false, Plan{Build: true}},
	}
	for _, c := range cases {
		if got := Decide(c.st, c.z, c.l, c.stamp, c.g, c.built); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestSlotPath(t *testing.T) {
	for _, ok := range []string{"games/AP_1/AP_1_P1_A.apznx", "x.apznx"} {
		if SlotPath(ok) != nil {
			t.Errorf("refused %q", ok)
		}
	}
	for _, bad := range []string{"", "/etc/passwd", "../x", "..", "games/../../x", `games\x`, "https://evil/x", "games//x"} {
		if SlotPath(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestInputs(t *testing.T) {
	dir := t.TempDir()
	line, _ := invite.Invite{Files: "https://f.example.com", User: "u", Pass: "p", Player: "P2"}.Encode()
	inv := filepath.Join(dir, "P2.kaeporal-invite")
	os.WriteFile(inv, []byte(line+"\n"), 0o644)
	nup := filepath.Join(dir, "game.NUP")
	os.WriteFile(nup, nil, 0o644)
	other := filepath.Join(dir, "notes.txt")
	os.WriteFile(other, []byte("hello"), 0o644)

	dump, i, err := Inputs([]string{inv, nup})
	if err != nil || dump != nup || i == nil || i.Player != "P2" {
		t.Fatalf("got %q %+v %v", dump, i, err)
	}
	if _, _, err := Inputs([]string{other}); err == nil {
		t.Error("accepted a file that is neither")
	}
}
