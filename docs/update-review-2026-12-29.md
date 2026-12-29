# Update review for game four

**Keep the current projects. Stage zootr-nx 0.45.0 and Longshot 4.3.1 with Archipelago 0.6.8.**
Keep the 0.3.0 launcher, 0.38 world and 4.2 builder available together for game three. Its AP contract is 11.
The [new world](https://github.com/TurtIeSocks/zootr-nx/tree/v0.45.0/ap/znx) uses 15.

## Staging results on December 29

The signed manifest and existing room still refer to game three. The proposed 0.4.0 launcher, host build
and lab changes are local. Keep the game-three image for rollback before rebuilding the host.

| Test | Result |
|---|---|
| Clean Linux install and upgrade from a game-three copy | Both passed slot and mod checks. The upgrade archived the old save trees. The player CLI owns AP history. A matching developer CLI uses a separate configuration. |
| Signed host repair | On a disposable 412906 save, I cleared one visit flag. The launcher made a save backup, applied signed fix 91 and recorded the id. I verified the new value and restored the original state. A failed backup now postpones host fixes even after three failures. |
| Saria and Hyrule Field | Using matching 0.45 diagnostics with skipped cutscenes, the bridge event registered, time advanced from 07:35 to 07:49, the map worked and the field track was present on return. No repair ran. Keep the conditional rules until the other starts pass. |
| Two Linux clients on local AP, 412902 | Six opening checks, one item in each direction and no duplicates on reconnect. An older save without the items recovered them from AP. After manual saves and a full server and client restart, both items persisted, the Hookshot stayed at level one and neither client reported a second grant. |
| Child warp safety, 412902 | Prelude reached the Market. Serenade reached Hyrule Field. Both players used System → Warp to get back to Kokiri Forest and the game saved both items. |
| Adult warp safety, 412906 | After placing adult Link at the GTG entrance with the developer CLI, Save was available. System → Warp → To the Temple of Time returned control in the adult Market. This tests the emergency return independently of the original gray Save bug. |
| Water Temple, 412906 | With the Iron Boots and Zora Tunic, I exited to Sacred Forest Meadow, walked back into Water Temple and exited to the same spot again. System → Save wrote a new file afterward. This leaves the boss door and other shuffled pairs untested. |
| Market, 412906 | The patched generator passed the post-balance checks for both slots. All six chosen doors moved in each world. The physical building routes still need day and night tests. |
| Ten further two-player rooms, 413000–413009 | All six presets passed the dungeon and boss audit after balancing. In the five Market rooms, exactly the six intended interiors moved in each slot and every return was paired. |
| Windows | The official CLI installed Test2 under Wine. The developer build exposed the required commands. Native gameplay, the reported crash route and the Windows release job remain unverified. |

The opt-in host status now flags the two game-three quest symptoms below. Neither symptom triggers an automatic
credit, quest rewind or teleport. The sections below document the original investigation and release criteria.

## Selected Soul Hunters setup

The [full preset](lab.md#game-four-with-the-full-soul-hunters-shuffle) adds all 33 eligible grotto holes
and eight boss doors to the building and dungeon pool. The four single-age grottos stay fixed. All 81
entrances changed in each of the eight test worlds from seeds 415680 through 415683. Each world kept
322 checks. Of the 64 boss rooms, 26 were behind grotto holes, 18 behind buildings, eight behind dungeon
entrances and 12 behind boss doors. One world had two consecutive dungeons connected by a boss door.
These counts describe the tests. Other seeds can differ.

On a disposable Linux profile for test slot 2 of 415680, I used the developer CLI to position Link
at two shop doors and controller inputs to open them. One led to a boss arena before finding the soul.
The ordinary exit returned to the shop exterior. The other led to a grotto whose leaf took Link back
to the correct exterior. Positioning Link directly on the first dungeon's boss-door trigger in the chain
loaded the expected second dungeon. That test skipped the normal approach and key check.

The [menu warp code](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-hook/src/starts.rs#L239-L276)
falls back to the age's start for a boss room reached from an exterior. An ordinary paired exit and
the [post-fight blue warp](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-edits/src/blue_warps.rs)
are different transitions. Test a fight and its reward, the blue warp, the locked door and a reload
before relying on the complete sequence.

## Earlier trials with buildings and dungeons

The [two new presets](lab.md#game-four-with-buildings-and-dungeons-together) expand the six-door experiment
to all 29 interiors and 11 dungeon entrances. They also allow all song and owl destinations. Keep spawns
fixed for the menu return. A walking exit without items is no longer a requirement for each warp.

In the first stock mixed test, 16 of one player's 40 exterior doors led straight to an outdoor exit.
The host patch now keeps exterior and return directions separate and checks building access during placement
and after balancing. In the two-player Souls trial (415660), 10 and 9 dungeons appeared behind building doors.
In the Hunt trial (415661), 10 did in each world. All four slots retained 322 checks each. The official
Linux CLI installed each one with matching door and warp history. Physical crossings remain untested on these seeds.

## What changed since December 20

| Component | Decision | Evidence |
|---|---|---|
| [zootr-nx 0.45.0](https://github.com/TurtIeSocks/zootr-nx/releases/tag/v0.45.0) | Test the Dec 28 stable tag, commit `1539b9a`. | [Seven releases](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/CHANGELOG.md) added entrance pools, key options, hints and substantial route changes. The world, item and option data in the released AP archive match the tag byte for byte. |
| [Longshot 4.3.1](https://git.magicbean.dev/MagicBeanDev/Longshot/releases/tag/v4.3.1) | Try the patch release after [4.3.0](https://git.magicbean.dev/MagicBeanDev/Longshot/releases/tag/v4.3.0). | The Linux builder discovered the mod, accepted the existing trust format and compiled the game in 2 minutes 55 seconds with shader preparation deferred. Check Windows separately. |
| [Archipelago 0.6.8](https://github.com/ArchipelagoMW/Archipelago/releases/tag/0.6.8) | Keep the current server and generator version. | Still the latest stable and the released world's minimum. All trials used this generator offline. |
| [OOTRR 0.9.1](https://github.com/ootrando/ootrr/releases/tag/v0.9.1) | Keep as the first alternative. | Both the [stable guide](https://github.com/ootrando/ootrr/blob/v0.9.1/archipelago/README.md#limits-for-now) and [nightly guide](https://github.com/ootrando/ootrr/blob/nightly/archipelago/README.md#limits-for-now) still require Longshot and a separate client. Some frog, scrub and other checks remain invisible to that client. |
| [OOT Remake Archipelago beta 2](https://github.com/RAjeux/OOT-Remake-Archipelago/releases/tag/v0.10.4-beta.2) | Revisit when both players' platforms are supported. | The [launcher](https://github.com/RAjeux/OOT-Remake-Archipelago#play) now uses Triforce, still requires Windows x64 and entered public beta on Dec 29. |

[Triforce](https://git.triforceproject.com/triforce/downloads/releases/tag/v1.0),
[Hookshot](https://github.com/ItsNotRexed/Hookshot/releases/tag/v3.0.2) and
[HeyListen](https://github.com/Sacrappy/HeyListen/releases/tag/v0.4.4) have the same stable versions as in the
[last review](update-review-2026-12-20.md). Test [Pangolin CLI 0.25.0](https://github.com/fosrl/cli/releases/tag/0.25.0)
separately so a tunnel change cannot obscure a gameplay regression.

## Two launcher problems found during the initial review

I tested the official Linux binaries for 0.39 and 0.45. Both reject `dev` and `flagmap`.
The [release build](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/.github/workflows/release.yml#L280-L283)
omits the [developer commands](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-cli/Cargo.toml#L16-L21).
This also changes [which targets the CLI sees](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-cli/src/cli/mod.rs#L54-L59).

1. With [Kaeporal's current harness target](../internal/player/run.go), 0.45 `ap open --mod-dir` returned success
   and wrote the mod. It created neither the installation marker nor the history entry AP uses.
   With a player target in the same private directory, both slots installed. The marker, selected player,
   seed, settings, version and compatibility number matched. Keep the [installation check](../internal/player/installed.go).
2. Even after that change, the retail executable cannot run the [host repair loop](../internal/player/fixes.go).
   Give diagnostics its own target and executable. Test a developer build from the same tag on both platforms.
   Keep the official player executable for installation and AP. Check capabilities before offering repairs.
   Never let diagnostics install a slot or inherit a different game's profile.

## Private room tests

The previous host patch targeted 0.38. The trial used a separate copy
of the 0.45 world, verified against the published SHA-256. Its [entrance search](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/ap/znx/__init__.py#L539-L552)
stops when it reaches victory. The lab kept collecting until it had victory, every required dungeon entrance
and all eight boss events. It repeated the check using actual progression across both players after balancing,
before the existing hint calculation.

The first attempt failed even with every door open. The new data includes a permanently closed child Forest Temple
entry and a child Water Temple entry requiring child Iron Boots. Our preset enables neither. The corrected test
requires the eleven shuffled dungeons and the fixed castle, with both ages at Deku Tree, Dodongo's Cavern and Spirit.
Revisit those age requirements before enabling equipment for both ages.

| Private trial | Boss rooms | Building doors moved per slot | Grottos moved per slot |
|---|---|---|---|
| 412902, closest to game three | Shuffled | 0 / 0 | 0 / 0 |
| 412904, all places | Fixed | 27 / 27 | 31 / 33 |
| 412905, buildings only | Fixed | 28 / 27 | 0 / 0 |
| 412906, six Market doors | Fixed | 6 / 6 | 0 / 0 |

All eight slots had 322 checks each. The audits verified paired returns, separate entrance pools, shop prices,
six free Great Fairies, the starting ocarina and each player's starting song. The new [warp table](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/ap/znx/warps.py)
puts Prelude in the Market and Serenade in Hyrule Field at both ages. Each area has an unconditional walking exit
in logic. Spawns, overworld, owls and warp destinations stayed fixed. Physical exits still need play tests.

**Game four suggestion.** Keep dungeon shuffle and two cheap items per shop. Try the six Market doors with
bosses back in their own temples. The Bazaar, Potion Shop, Shooting Gallery, Bombchu Bowling, Bombchu Shop
and Treasure Chest Game trade places. Keep the other 23 building doors, all grottos and the town layout familiar.
Use ten entrance hints. This is a host experiment. The stock option shuffles all 29 interiors.
I restricted the [generator's door choices](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/ap/znx/doors.py#L87-L102)
before placement, then verified both installed slot histories retained the exact routes. Test day and night access
and the exit from each interior before choosing it.

The lab used [0.45 options](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/ap/znx/data/options.json)
`open_forest: open`, `dungeon_rewards: anywhere`, `keys: anywhere`, `key_rings: 'on'` and `boss_keys: anywhere`.
Keep the keys local and separate. The individual skip list is gone. I used `skip_cutscenes: true` for lab speed.
Choose the story preference separately. All trials kept the six-medallion bridge and all six trials.

## Headless play on Linux

I ran the first slot of 412902 with Longshot 4.3.1, the 0.45 mod, a private profile and no AP server or
Kaeporal repair loop. The first cold launch stopped during pipeline preparation. A retry reached play.
The 0.38 diagnostic executable on a separate harness target read the clock and flags. Its request to
teleport to the bridge failed, so it cannot serve as a proven replacement for the missing developer commands.

On a fresh run, Longshot's own map teleport reached child Hyrule Field. The clock advanced from 06:24 to
06:36. The screenshots and text checks confirmed both the Kokiri Forest and Hyrule Field map pages.
Both visit flags and the arrival flag were already true at the forest start. Neither field sample named a
music track. This route bypassed Saria, and the game ran with audio output disabled.

Keep the [field rules](../internal/player/fieldfix.go) conditional for now. Test the normal bridge crossing
with scenes on and off, a second crossing, a shuffled arrival and a reload before retiring any rules.
The opening quest page also showed `MsgNotFound` in the description, as in a saved 0.38 lab capture.

Local test files are under `.kaeporal-lab/review-1229/`. The numbered folders contain the player files,
generation logs and private output. The experimental host changes live in `trial.py`, the checks in
`audit.py` and the limited installation test in `market.py`. The two headless attempts used `smoke.py`
and `direct.py`. Keep all room archives and captures private. The [regular lab](lab.md) now targets 0.45 under `.kaeporal-lab/game-four/`.

## What to do about game three's problems

The final server save recorded 291 and 308 checks out of 322 per player, 599 in total.
This includes the manual Darunia credit. The first slot finished with all eight Heart Containers
and 36 Pieces of Heart accounted for on the server. An AP check establishes what the server recorded.
Inventory still needs an independent check when a client crashes or a save rolls back.

| What happened | Evidence and action for game four |
|---|---|
| King Zora returned after the diving game | The old saves show the Water quest dropping from Step07 to Step05. The [new route rules](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-logic/data/areas/zora-domain/map-child/links.drawn.toml#L17-L33) account for the king blocking passage from behind too. That does not establish that the quest can no longer regress. Try `king_zora_moved: true`, as in 412905 and 412906. This trades the letter quest for a shuffled bottle. Keep Jabu open. Test diving, leaving and reloading. |
| An apparent letter and Hookshot deadlock | The letter and Hookshots were placed. A final list of checked locations cannot establish every route that was available at the time. Recheck progression from the last saved inventories when a stall occurs. The generator can model routes that collision or a missing grant then prevents. |
| Darunia danced without giving the reward | The [new reward detector](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-logic/src/holders/gifts/table.rs#L354-L369) still requires scene 0030. Game three recorded 0025 and a completed quest, with 0030 missing. Keep Darunia and the rolling Goron excluded from progression. Flag a discrepancy for host review after the player regains control. A completed quest alone never authorizes a credit. |
| Fire and Shadow keys were missing in play | Game three already kept keys local. The [new code](https://github.com/TurtIeSocks/zootr-nx/blob/v0.45.0/crates/zootr-hook/src/small_keys.rs) distinguishes keys found from keys held and can bundle boss keys. Reproduce the underwater Fire ring and the Shadow chest on a disposable file. Compare the AP check, both counters and door use before and after reload. A zero balance can mean keys were spent. Never refill it automatically. Defer bundling until both grants pass. |
| Water Temple exits and unexpected boss destinations | 0.40 removed a small-key requirement at Morpha's door. That change concerns a lock. Test each side of the lake entrance and the boss threshold at least twice, including after reload. Keep boss shuffle off in the proposed room until the destinations agree with the slot. Keep jumps and rescues manual. |
| Two Windows crashes on Dec 28 | Both sessions went from Shadow Temple to adult Kakariko and reported the Windmill Adult Chest before the crash. The entire guest backtrace matches, starting at `0x81543204`. Different worker threads read guest address `0x68` at `longshot-game.exe+0x1c4ab46`. This suggests a reproduction route. It does not identify the cause. Compare 4.3.1 with 4.2 on the same test slot using the guest stack, since executable offsets can change. |
| Gray Save and blocked warps | Repeating the GTG exit did not reproduce the fault. The [Shooting Gallery workaround](player-guide.md#if-save-stays-gray-and-you-cannot-warp) restored saving in game three. Test after a dungeon exit, unfinished minigame and boss retreat separately. Warn about recent unsaved checks. Never force a save or clear event locks. |
| Warp songs still looked like green rupees | Changes to song models and water visibility do not prove that the local and foreign AP models are correct. Capture a local pickup and one for the other slot, then compare the grant and the appearance separately. |
| Fire cells, Kakariko events, King Zora thaw and Great Fairy grants | Retain the existing cell and Kakariko exclusions. Test the thaw reward before and after Morpha, and verify an owned fairy item after reloading. Keep the frozen start until that test passes. |
| Sheik at the Temple and Light Arrows | The final server save confirms both checks for player one. The sword approach checks Forest completion. Keep both checks separate in hints and diagnostics. |

## Release order

1. Keep the completed room, manifests, slot files, profiles and saves together. Archive before any room change.
2. Test the launcher on a clean profile and an upgrade from a **copy** of game three. Retain the old harness behavior for 0.36 through 0.38. The new history includes a warp field even when no songs move.
3. Port the host checks and [lab audit](../tools/lab_setup.py) together. Reject a missing return, age, boss or starting song. Require all six selected doors to change and all other interiors to stay put for the Market variant.
4. Run two AP clients with fresh saves. Verify delivery in both directions, a reconnect and a reload. Require an actual backup before any host repair, even after repeated copy failures. Check one signed repair on a disposable file. Prevent duplicate grants.
5. Test the Windows crash route and both players' emergency exits, including the menu warp while inside a dungeon. Verify the Market experiment in play. Fall back to fixed buildings if any route is unsafe.
6. Only after these checks, update the matching server world, client assets and signed manifest as a set. Keep rollback builds available and increase the manifest serial even on rollback.
