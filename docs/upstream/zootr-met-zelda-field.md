# Met Zelda: Hyrule Field's clock and music never start

Draft for a zootr-nx issue. Found with zootr-nx v0.17.0 (znx v0.17.0 world). The same code is in v0.20.0.

## What happens

With the Met Zelda setting on, the first visit to Hyrule Field shows no Kaepora Gaebora. The field music does not play.
The day-night cycle does not start: the sun stays still, and night never comes. Beating the Deku Tree does not change
this. It happens in a solo seed and in an Archipelago seed.

## Cause

`presets::met_zelda()` sets `Step_Goto_HyruleCastle` to `Complete`. The field's first arrival is the entry point
`Goto_HyruleCastle_Kaepora_00`. A map trigger (`HyruleField_Child_Prefab_de5f.logic.module`) starts it only at an early
step of that quest. Thus the entry never runs, and nothing else sets what it sets:

| State | Set by `Goto_HyruleCastle_Kaepora_00` | Effect when not set |
|---|---|---|
| `HyruleField_ArriveEntrance` | true | the clock waits (the "Clock Runs" preset sets only this) |
| `Dm_HrlField_0000`'s `EventTrigger_SetTime` | a set-time call | the clock waits until a set-time call, also with the flag set |
| `HyruleField_ChangeENV` | false | the field keeps `MainField_Bluesky_First` (`ConditionEnvTimePalette` in `HyruleField_Child`'s WorldParam) |
| `HavePlayedEvent.Dm_HrlField_0000` | true | `BGMGeneralParam_Default`'s `SequenceRangeDisableBgm` keeps the music off from `HavePlayedEvent.Dm_Kokiri_0155` to this flag |

Saria's farewell on the bridge (`KokiriForest_ArriveLostWood`) still runs, and it sets `HyruleField_ChangeENV` to true.

## Fix that works

We wrote these values in a running game through the bridge, in a save that was stuck as described:

```
zootr set HyruleField_ArriveEntrance true
zootr set HyruleField_ChangeENV false
zootr set HavePlayedEvent.Dm_HrlField_0000 true
zootr set HavePlayedEvent.Dm_HrlField_0005 true
zootr set HavePlayedEvent.Dm_HrlField_0010 true
zootr dev time 16
```

After a field reload, the music played. After the `dev time` call, the sun moved, and night came.

A seed fix can do the same: set the flags in the Met Zelda preset, and rewrite `Goto_HyruleCastle` so that the bridge
banc change (or the field's boot) does `EventTrigger_SetTime(7, 30)` and sets `HyruleField_ChangeENV` back to false.
`cutscenes::FIELD_ARRIVAL` already makes a set-time call when it skips the arrival. Met Zelda also needs that call.

## Settings

Met Zelda, open forest, Kakariko gate open, Door of Time open, no tutorials. The other settings do not change the result.
