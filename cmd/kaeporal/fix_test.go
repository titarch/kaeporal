package main

import (
	"strings"
	"testing"
)

func TestParseFix(t *testing.T) {
	f, err := parseFix(strings.Fields("once set A true set B 2 when C=Step03 note the tower lift"))
	if err != nil || !f.Once || len(f.Do) != 2 || f.Do[1].Value != "2" || f.When[0].Is != "Step03" || f.Note != "the tower lift" {
		t.Errorf("%+v %v", f, err)
	}
	f, err = parseFix(strings.Fields("give Item_Wallet_Medium note a wallet"))
	if err != nil || !f.Once || f.Do[0].Item != "Item_Wallet_Medium" || f.Note != "a wallet" {
		t.Errorf("%+v %v", f, err)
	}
	if f, _ := parseFix(strings.Fields("give Item_Bombchu 10")); f.Do[0].Count != 10 {
		t.Errorf("%+v", f)
	}
	f, err = parseFix(strings.Fields("once teleport GanonCastle/Entrance time 7 note back to the castle"))
	if err != nil || len(f.Do) != 2 || f.Do[0].Op != "teleport" || f.Do[1].Value != "7" {
		t.Errorf("%+v %v", f, err)
	}
	for _, bad := range []string{"rule set A true", "once set A", "once when C", "run sh", "once oops"} {
		if _, err := parseFix(strings.Fields(bad)); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}
