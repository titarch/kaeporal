package player

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/fetch"
	"github.com/titarch/kaeporal/internal/invite"
	"github.com/titarch/kaeporal/internal/room"
)

// given is given.json: the gifts this PC gave, for one game
type given struct {
	Game string `json:"game"`
	IDs  []int  `json:"ids"`
}

func (l Layout) Given() string { return filepath.Join(l.Root, "given.json") }

// gifts: this player's gifts for game not given yet. A missing or bad gifts.json gives none.
func (r *runner) gifts(ctx context.Context, i invite.Invite, game string) []room.Gift {
	b, err := fetch.Get(ctx, strings.TrimRight(i.Files, "/")+"/gifts.json", basicAuth(i), 1<<20)
	if err != nil {
		r.note("gifts: none (%v)", err)
		return nil
	}
	return pendingGifts(b, game, i.Player, r.readGiven(game))
}

func pendingGifts(b []byte, game, player string, done []int) []room.Gift {
	var g room.Gifts
	if json.Unmarshal(b, &g) != nil || g.Game != game {
		return nil
	}
	var out []room.Gift
	for _, x := range g.Players[player] {
		if room.GiftItem.MatchString(x.Item) && !slices.Contains(done, x.ID) && len(out) < room.MaxGifts {
			out = append(out, x)
		}
	}
	return out
}

func (r *runner) readGiven(game string) []int {
	var g given
	if readJSON(r.Layout.Given(), &g) != nil || g.Game != game {
		return nil
	}
	return g.IDs
}

func (r *runner) markGiven(game string, id int) error {
	ids := append(r.readGiven(game), id)
	return writeJSON(r.Layout.Given(), given{Game: game, IDs: ids})
}

// giveGifts gives each pending gift once Link is in play, and marks it given.
func (r *runner) giveGifts(ctx context.Context, game string, pending []room.Gift) {
	for len(pending) > 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(15 * time.Second):
		}
		if out, err := r.zootr(ctx, "dev", "state"); err != nil || !inPlay(out) {
			continue
		}
		g := pending[0]
		out, err := r.zootr(ctx, "give", g.Item)
		if err != nil {
			r.note("gift %d %s: %v: %s", g.ID, g.Item, err, bytes.TrimSpace(out))
			continue
		}
		if err := r.markGiven(game, g.ID); err != nil {
			r.note("gift %d: given, but not saved as given: %v", g.ID, err)
		}
		r.say("the host gave you an item (%s): open the menu to see it", g.Item)
		pending = pending[1:]
	}
}
