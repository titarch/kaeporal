package player

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/titarch/kaeporal/internal/room"
)

// zootr's Met Zelda (v0.17.0 to v0.33.0 at least) puts Goto_HyruleCastle at Complete, so the field's first-arrival
// event never runs, unless the field's cutscenes are skipped: no clock, no field music, the first-visit sky. A vanilla
// quest reaches Complete only after that event, so with Complete each repair below is a no-op unless the event was
// skipped.
const fieldNote = "Hyrule Field and the map: go through a loading zone once, then the sun moves"

// field: a rule of the built-in field fix: when the quest is Complete and name is stuck, do steps.
func field(id int, name, stuck string, steps ...room.Step) room.Fix {
	return room.Fix{ID: id, Note: fieldNote, When: []room.Cond{{Name: "Step_Goto_HyruleCastle", Is: "Complete"}, {Name: name, Is: stuck}}, Do: steps}
}

func set(name, value string) room.Step { return room.Step{Op: "set", Name: name, Value: value} }

// builtinFixes are rules kaeporal carries (ids below 0: never recorded as done).
var builtinFixes = []room.Fix{
	// BGMGeneralParam: no field music from Saria's farewell (Dm_Kokiri_0155) until this flag
	field(-1, "HavePlayedEvent.Dm_HrlField_0000", "false",
		set("HavePlayedEvent.Dm_HrlField_0005", "true"),
		set("HavePlayedEvent.Dm_HrlField_0010", "true"),
		set("HavePlayedEvent.Dm_HrlField_0000", "true")),
	// Saria's farewell sets it again on a new file, so it is not one-shot
	field(-2, "HyruleField_ChangeENV", "true", set("HyruleField_ChangeENV", "false")),
	// with the sky off and the field's visit flag, the sun moves after a zone change: no set-time call needed
	field(-3, "HyruleField_ArriveEntrance", "false", set("HyruleField_ArriveEntrance", "true")),
	// the forest's first arrival sets it, and a zootr start skips that: without it every map page says
	// "Unavailable right now"
	field(-4, "IsVisitLocation.KokiriForest", "false", set("IsVisitLocation.KokiriForest", "true")),
	// set by the field's arrival event: without it the field's map page says "???"
	field(-5, "IsVisitLocation.HyruleField", "false", set("IsVisitLocation.HyruleField", "true")),
}

// inPlay: `zootr dev state` says a save is loaded and Link is free (the title screen has no map; dev requests need Link)
func inPlay(out []byte) bool {
	// (zootr 0.33 adds lines after the first: "rescues: 0, last good arrival ...")
	s, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	map_, rest, ok := strings.Cut(strings.TrimSpace(s), " as ")
	return ok && map_ != "" && !strings.Contains(rest, ",") && (rest == "child" || rest == "adult")
}

// visitFix: the built-in rule for the area in `dev state`: its IsVisitLocation flag, set on a normal arrival. A shuffled
// door (dungeon shuffle) skips that arrival, and the area's map page then says "???".
func visitFix(state []byte) (room.Fix, bool) {
	if !inPlay(state) {
		return room.Fix{}, false
	}
	s, _, _ := strings.Cut(strings.TrimSpace(string(state)), "\n")
	area, _, _ := strings.Cut(s, " as ")
	area = strings.TrimSuffix(strings.TrimSuffix(area, "_Child"), "_Adult")
	name := "IsVisitLocation." + area
	if !room.ValueName.MatchString(name) {
		return room.Fix{}, false
	}
	return room.Fix{ID: -6, Note: "this area's map page", When: []room.Cond{{Name: name, Is: "false"}},
		Do: []room.Step{set(name, "true")}}, true
}

func (r *runner) zootr(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	program, config := r.Layout.Zootr(), r.Layout.ZootrConfig()
	if r.splitCLI {
		program, config = r.Layout.Diagnostics(), r.Layout.DiagnosticsConfig()
	}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = append(filterEnv(os.Environ()), "ZOOTR_CONFIG="+config)
	cmd.Dir = r.Layout.Root
	return cmd.CombinedOutput()
}
