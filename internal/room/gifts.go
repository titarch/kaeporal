package room

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Gifts is gifts.json: items kaeporal gives straight into a player's game, once each. For a check recovered from the
// room whose item is the player's own: zootr's client never takes own-world items from the room.
type Gifts struct {
	Game    string            `json:"game"`
	Players map[string][]Gift `json:"players"`
}

type Gift struct {
	ID   int    `json:"id"`
	Item string `json:"item"`
}

// GiftItem is an item actor name as `zootr give` takes it (zootr items lists them)
var GiftItem = regexp.MustCompile(`^(Item|Obj|TBox)_[A-Za-z0-9_]{1,64}$`)

const MaxGifts = 100

// AddGift adds one gift for player to public/gifts.json, for the game in public/active.json.
func AddGift(public, player, item string) (Gift, error) {
	if !GiftItem.MatchString(item) {
		return Gift{}, fmt.Errorf("%q is not an item actor name (Item_, Obj_ or TBox_)", item)
	}
	var a Active
	b, err := os.ReadFile(filepath.Join(public, "active.json"))
	if err != nil {
		return Gift{}, err
	}
	if err := json.Unmarshal(b, &a); err != nil {
		return Gift{}, fmt.Errorf("active.json: %w", err)
	}
	if _, ok := a.Slots[player]; !ok {
		return Gift{}, fmt.Errorf("the current game %s has no player %q", a.Game, player)
	}
	g := Gifts{Game: a.Game, Players: map[string][]Gift{}}
	if b, err := os.ReadFile(filepath.Join(public, "gifts.json")); err == nil {
		var old Gifts
		if err := json.Unmarshal(b, &old); err != nil {
			return Gift{}, fmt.Errorf("gifts.json: %w", err)
		}
		if old.Game == a.Game && old.Players != nil {
			g = old
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Gift{}, err
	}
	id := 0
	for _, gs := range g.Players {
		for _, x := range gs {
			id = max(id, x.ID)
		}
	}
	if len(g.Players[player]) >= MaxGifts {
		return Gift{}, fmt.Errorf("%s already has %d gifts", player, MaxGifts)
	}
	gift := Gift{ID: id + 1, Item: item}
	g.Players[player] = append(g.Players[player], gift)
	return gift, writeGifts(public, g)
}

func writeGifts(public string, g Gifts) error {
	data, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(public, "gifts.json"), append(data, '\n'))
}
