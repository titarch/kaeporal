package player

import "testing"

func TestPendingGifts(t *testing.T) {
	b := []byte(`{"game":"AP_1","players":{"a":[{"id":1,"item":"Item_Bow"},{"id":2,"item":"Item_../x"},{"id":3,"item":"Item_Hookshot"}],"b":[{"id":4,"item":"Item_Bow"}]}}`)
	got := pendingGifts(b, "AP_1", "a", []int{1})
	if len(got) != 1 || got[0].ID != 3 {
		t.Errorf("%+v", got)
	}
	for _, c := range []struct{ game, player string }{{"AP_2", "a"}, {"AP_1", "c"}} {
		if got := pendingGifts(b, c.game, c.player, nil); len(got) != 0 {
			t.Errorf("%v: %+v", c, got)
		}
	}
	if pendingGifts([]byte("not json"), "AP_1", "a", nil) != nil {
		t.Error("bad json gave gifts")
	}
}
