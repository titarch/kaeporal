# Update review for the third game

**Keep Longshot and zootr-nx.** Test Longshot 4.2.0 with zootr-nx 0.38.0 in a separate profile. Keep Archipelago (AP) 0.6.8.
The first change belongs in Kaeporal. A version update alone breaks the connection to the game.

## Launcher compatibility

Since 0.36, the [zootr command line](https://github.com/TurtIeSocks/zootr-nx/commit/236b0967fe43bbf8e6da80ed95af45fb58d203c4)
uses only targets with `"harness": true`. Kaeporal calls [`zootrConfig`](../internal/player/run.go) twice.
Version 0.2.1 omits that field.

I reproduced the failure on Linux. With the current configuration, `ap open --mod-dir` exited successfully and wrote the mod.
It did not register the installed seed. Then `dev state` reported `no harness target`.
The [AP client](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr-live/src/ap/live.rs#L29-L36)
needs that record. This also affects the bridge that Kaeporal uses for repairs.

Kaeporal 0.3.0 sets the field on its dedicated target for 0.36 and later.
It [checks the installation](../internal/player/installed.go) against the room's slot file and zootr history.
It repeats the check after writing the final game path. Missing or stale records trigger a new install on startup.
The [two-player test](lab.md#two-player-test-on-linux) covered both slots.

With that field in a temporary configuration, the Linux release installed all four test slots from two rooms.
Longshot found the ExeFS patch without Kaeporal's extra `mod.json` and accepted the existing trust format.
Another seed changed the code hash. Keep the trust check for each seed.
Remove the extra file write after a build and restart test on both systems.

## Versions and alternatives

| Component | Current | Candidate | Reason |
|---|---|---|---|
| [zootr-nx](https://github.com/TurtIeSocks/zootr-nx/releases/tag/v0.38.0) and `znx.apworld` | 0.33.0 | 0.38.0, Dec 19 | Five stable releases. Better dungeon logic, song models, new goals and the same built-in AP client. |
| [Longshot](https://git.magicbean.dev/MagicBeanDev/Longshot/releases/tag/v4.2.0) | 4.1.0 | 4.2.0, Dec 19 | Performance and shader changes. The builder still finds the mod and reports the build folder. |
| [Archipelago](https://github.com/ArchipelagoMW/Archipelago/releases/tag/0.6.8) | 0.6.8 | Keep | Latest stable version and the [minimum for this world](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/archipelago.json). |
| [Pangolin CLI](https://github.com/fosrl/cli/releases/tag/0.24.3) | 0.23.0 | 0.24.3, separately | The series includes [DNS fixes](https://github.com/fosrl/cli/releases/tag/0.24.2). Test site registration, file access and the room connection separately from gameplay. |

The [AP options](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/data/options.json) now include boss entrances,
boss souls, locked buildings, frog rewards and new goals. The first three add more ways to block a route.
The candidate shuffles boss rooms separately and checks all eight boss events. Boss souls and building locks stay off.
Keep the existing randomizer tab, colored keys and [Try Again](https://github.com/TurtIeSocks/zootr-nx/blob/v0.33.0/crates/zootr/src/retry.rs) behavior.
Both slots in the last game had two frog checks. Set `frogs: heart_pieces` to keep those two.
The [test preset](../host/archipelago/lab.yaml) also skips the Epona race, sets each Great Fairy price to zero and lets Ice Arrows melt red ice.
The [Dec 20 test failures](https://github.com/TurtIeSocks/zootr-nx/issues/1725) concern later commits on the development branch.

[OOTRR 0.9.1](https://github.com/ootrando/ootrr/releases/tag/v0.9.1) dates from Dec 5. Several contributors still work on
[nightly](https://github.com/ootrando/ootrr/commits/nightly/), including AP settings, boss souls and ice traps.
Its [AP guide](https://github.com/ootrando/ootrr/blob/v0.9.1/archipelago/README.md#limits-for-now) still lists experimental support,
a separate client, checks the client cannot see and item restrictions. Its bridge requires Longshot.
Keep OOTRR as the first alternative to test if a stable release removes those limits.

[Triforce 1.0](https://git.triforceproject.com/triforce/downloads/releases/tag/v1.0) supports Windows and Linux and offers an OOTRR updater.
The separate [remake AP launcher](https://github.com/RAjeux/OOT-Remake-Archipelago#play) requires Windows and is still in alpha.
[Hookshot 3.0.2](https://github.com/ItsNotRexed/Hookshot/releases/tag/v3.0.2) and
[HeyListen 0.4.4](https://github.com/Sacrappy/HeyListen/releases) have older stable releases.
I found no clear gain for this two-player setup that justifies a new builder, bridge and recovery process.

## What changed since the last game

I compared the [0.33 world](https://github.com/TurtIeSocks/zootr-nx/blob/v0.33.0/ap/znx/data/world.json)
with the [0.38 world](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/data/world.json).
The 0.38 world data and options matched the published `znx.apworld` byte for byte.
The results below distinguish the generator rules from what happens during play.

| Last symptom | Evidence in 0.38 | Action for game three |
|---|---|---|
| Fire Temple boss key loop needs a key | The check now requires a key ring or a small key in rings mode. The [automatic door opening](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/keys/doors.rs#L67-L76) applies only to vanilla keys with shuffled chests. | Trust the new placement rule. Leave the door locked. |
| Lon Lon Ranch scrub grotto has a bomb rock | The old entrance was free. The new route to room 02ao requires explosives or a child with the Hammer option. | Keep normal access. No repair needed. |
| A loose song looks like a green rupee | [Song models](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/notes/mod.rs) now show one note or a pair for a warp song. | Check one local song during play. A foreign item can have a different model. |
| No clock, music, normal sky or field map | The [clock](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/presets.rs#L80-L95) is automatic. The old clock option set the same two flags. The [Saria skip](https://github.com/TurtIeSocks/zootr-nx/commit/c593fd090fc8e6ad979de3f9d9fabd935f961061) now changes the bridge arrival and sky. | Test the first crossing without Kaeporal writes. An early write can hide the result. See the rule list below. |
| Map unavailable in the forest or after a shuffled door | All four test installs set the Kokiri Forest visit flag. They did not set the field visit flag at the start. The last game still needed the current-area rule. | Retire the blanket dungeon fix. Keep the current-area rule until a shuffled arrival works without it. |
| Darunia stops dancing or the rolling Goron disappears | The [earlier Darunia report](https://github.com/TurtIeSocks/zootr-nx/issues/1291) concerns access to the room. I found no new recovery for a quest that already advanced. | Exclude both rewards from progression. Never rewind the quests. |
| Jabu refuses the fish after an early dungeon clear | The [mouth changes](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/jabu_mouth.rs) cover adult access and the open preset. I found no fix for this child sequence. | Use `jabu_open: true` if skipping the fish is acceptable. Both Linux installs with this preset set both flags. This also changes the generator logic. |
| Water Temple switch fails or a child gets stuck inside | [The air wall fix](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/water_temple.rs) predates the last game. The switch and shutter remain. The new water levels affect logic. | Test the switch before the Ice Cavern and test both directions of shuffled doors. Keep teleport manual and check the actual destination. |
| The Great Fairy shows Fire Arrows but the item is absent | The [new prices](https://github.com/TurtIeSocks/zootr-nx/releases/tag/v0.37.0) do not establish that the grant works. | Compare the local reward, the room check and the inventory after the scene. Require host confirmation for a grant. |
| Fire Temple cell chests stay closed after Volvagia | [Cell flags](https://github.com/TurtIeSocks/zootr-nx/tree/v0.38.0/crates/zootr-logic/data/areas/fire-temple) still depend on prisoner events. Nine chests use them. The previous repair covered eight. | Protect these locations at generation until a test confirms the repair. See below. |
| Sheik or the burned windmill chest disappears | The Sheik rule checks three boss defeats. Neither check guarantees that the scene or the burned village remains available after Shadow Temple. | Exclude both checks from progression. Verify each separately before any recovery. |
| A local item fails to arrive after `/send_location` | The [client](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr/src/ap/client.rs#L340-L347) still requests other worlds' items. | Add a host recovery check with duplicate protection. |
| Music shuffle in AP | The released `zootr ap open --help` still has no `--audio`. | Leave this option out. |
| Windows takes minutes to load pipelines | The guest log identified an RTX 3070 and the preload marker. Longshot addresses shader preparation and memory use. [Preload behavior](https://git.magicbean.dev/MagicBeanDev/Longshot/issues/4223) remains a concern. | Time the first start and two restarts. Keep driver settings and cache files intact. Test the controller and scene changes. |

Rauru's gift comes at the start with the open Door of Time. The Light Arrows scene needs Bongo Bongo and Twinrova.
Fast Gerudo Fortress leaves one prisoner. The old seed used vanilla beans. The next player files already pair shuffled beans with automatic planting.
None of these cases needs a grant. The medallion page with a child remains unconfirmed. Compare both ages before any edit.

## What to automate

### Check the room before publication

Generate into a staging folder. The current [`just room-generate`](../justfile) publishes immediately.
Check both slot files before publication. Keep the results free of item names, destinations and hints about which dungeons matter.

The [previous notes](todo.md) assumed adult Link could enter the well in logic. Both releases set both adult entrance rules to false.
However, the [door generator](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/doors.py) can accept a layout that allows victory
even when some areas have no route. The [world](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/__init__.py#L510-L533)
excludes checks outside its reach. A bad door alone does not prove that the game is impossible.

In 17 of 28 test slots, the well led to a dungeon with only an adult landing in the AP data.
Only two of 14 rooms avoided that case for both players. This sample measures the layouts, not the chance of a crash.

Use the [stricter generator](lab.md#dungeon-access) for the next game. It checks each age during placement and checks all routes again after AP balances the items.
Stop before publication if either slot fails. Never change doors after placement.

### Protect the checks that can disappear

I tested the following additions to each player's existing `exclude_locations` list.
Keep the existing Biggoron and Skulltula entries.

```yaml
  - GC Darunias Joy
  - GC Rolling Goron as Adult
  - Kak Sheik in Kakariko
  - Kak Windmill Burned Chest
  - Fire Temple 1F Big Lava Room Lower Open Door Chest
  - Fire Temple 1F Big Lava Room Blocked Door Chest
  - Fire Temple 1F Near Boss Chest
  - Fire Temple 1F Boss Key Chest
  - Fire Temple 2F Boulder Maze Shortcut Chest
  - Fire Temple 3F Boulder Maze Lower Chest
  - Fire Temple 3F Boulder Maze Upper Chest
  - Fire Temple 3F Boulder Maze Side Room Chest
  - Fire Temple 3F Highest Goron Chest
```

The test used 14 disposable rooms with two anonymous players each. One used the migrated settings.
Seven added the open mouth and the first four exclusions. Six used the open mouth and all 13 exclusions.
All rooms generated. Across 212 added exclusions, I found 194 filler items and 18 traps. No progression item appeared there.
These exclusions reduce the number of rewarding checks. Remove the last nine once the cell repair passes a test.

To repeat the test, use AP 0.6.8 and the 0.38.0 world with player names `Test1` and `Test2`.
Use seed `920263262` for the migrated settings. For the four exclusions, use `920261823` and `202612201` through `202612206`.
For all 13, append each number from 7 through 12 to `20261220` as text.
Read `seed.json` and `placements.json` inside each slot. Count the item classes for excluded checks without printing item names.

### Retire or narrow existing rules

The [Linux test](lab.md#field-test) ran without the [built-in rules](../internal/player/fieldfix.go).
It used a fresh file and the actual loading zone after Saria's farewell.

- Leave −2, −3 and −4 off for this preset in staging. The sky flag, clock and forest map passed.
- Narrow −1 to `HavePlayedEvent.Dm_HrlField_0000` after the farewell and field arrival. Test a save reload before release.
- Let −6 set a missing visit flag in the current area. It covers −5 in the field. Retire the blanket dungeon fix.

The next candidate is an optional Fire Temple repair. The ninth flag is
[`#5984f34c` for the Near Boss Chest](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/crates/zootr-logic/data/areas/fire-temple/room-02-darunia-door/flags.toml).
Test a copied save before and after Volvagia. Require the correct seed and version, a confirmed boss defeat, a completed quest,
a missing flag and a free player in the affected area. Check that the cage still requires its switch.

Use the player's consent and require a successful backup. The [current loop](../internal/player/fixes.go) skips backups for built-in rules
and proceeds after three failed copies for host fixes. Stop on failure for this repair.
Set only the confirmed flag and read it again. Never mark the chest checked or grant its contents.

### Make recovery safe to repeat

The [AP server](https://github.com/ArchipelagoMW/Archipelago/blob/0.6.8/MultiServer.py#L2482-L2538)
handles `/send_location` and `/send` differently. A repeat of the second command can give another item.
The server also announces the item to the room.

1. Check the current game, exact slot and location ID against the live room.
2. Stop if the location is absent from the missing list or the room gives an uncertain result.
3. Check the owner in the slot file. Require host approval before recovery.
4. Record the operation by game, slot and location. Confirm the new check at the server.
5. Let AP deliver foreign items. For a local item, confirm that the original grant failed before one separate delivery.
6. If the result is uncertain, stop for review. Never retry a grant automatically.

Keep `just give` for verified inventory problems. Keep automatic item grants, quest rewinds and teleports off.

## Release order

1. Archive the finished room, saves, settings and signed manifest. The AP compatibility number changed from 3 to 11.
2. Test the launcher changes on a profile with an older slot. Fresh installs and upgrades from a copied profile passed on Linux.
3. Update [the tool pins](../versions.pins.json) and [the host world](../host/archipelago/Dockerfile) together in staging.
4. Remove `clock`. Replace `anju_one_cucco` with `anju_cucco_count: 1` and `one_big_poe` with `big_poe_count: 1`.
5. Keep key rings, the six-medallion bridge and the four selected cutscene skips. Keep the two entrance pools separate.
6. Check the randomizer tab and progress retention after a death. Check one local and one remote reward.
7. Test a reconnect, a save reload, the bridge, a signed repair and live status on Linux and Windows.
8. Test [controller input](https://git.magicbean.dev/MagicBeanDev/Longshot/issues/4281) and [scene changes](https://git.magicbean.dev/MagicBeanDev/Longshot/issues/4294) on Windows.
9. If Longshot fails these tests, repeat them on 4.1.0 with the new zootr. Keep the last working pair available.
10. After both systems pass, publish the matching room and signed versions together. Keep the serial increasing even for a rollback.

The [lab](lab.md) also tested the Linux build, gameplay and a connected local room. Windows still needs a play test.
