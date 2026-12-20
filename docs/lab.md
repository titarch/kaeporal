# Headless tests on Linux

Run `just lab smoke` to test a fresh game after setup. It takes about two minutes with a warm shader cache.
The first launch needs extra time to prepare shaders. No window, controller or active room is necessary.

The lab uses a Linux x86-64 host with Vulkan, Python 3.11 or later, PyYAML, just, curl and Docker.
Install ImageMagick 7 and Tesseract with English data for the map checks.
Use a local game dump. The test on December 20 used game version 1.1.1.

## Setup

1. Check for the local AP 0.6.8 image with `docker image inspect kaeporal-archipelago`.
   If it is absent, run `docker build -t kaeporal-archipelago host/archipelago`.
2. Run `just lab setup /path/to/game.nup`. For another test room, add `--seed 2026122043`.
3. Run `just lab smoke`. Read the report path in the output.

Setup checks the SHA-256 hashes of [Longshot 4.2.0](https://git.magicbean.dev/MagicBeanDev/Longshot/releases/tag/v4.2.0)
and the [zootr 0.38.0 tools](https://github.com/TurtIeSocks/zootr-nx/releases/tag/v0.38.0).
It creates two test slots and installs the first one with a private harness target.
It checks the installed slot, builds the game and writes the actual game path.
Setup archives any previous test profile in `.kaeporal-lab/runs/`.

The lab keeps its own home, settings, build, saves, mod and control socket under `.kaeporal-lab/`.
The socket permits reads and writes to the test game. Keep this directory private.
Captures and logs can contain spoilers. The lab starts neither the AP client nor Kaeporal's repair loop.
It leaves the live room, player profiles, version pins and signed manifest alone.

## Field test

The script moves any existing lab saves aside. It starts a fresh file and drives the menus with controller inputs.
It reads the forest map, moves Link to Saria's trigger and checks that her reward changed from unchecked to checked.
Link walks through the exit to Hyrule Field. This test omits the walk from the house to the bridge.

Each capture has a PNG and a JSON file in `.kaeporal-lab/captures/`.
The script checks the map title with OCR and samples the clock, active track and event flags.
It tests each repair separately on the disposable file. It crosses back to the forest and returns to the field.
After a normal shutdown, the script archives the trial saves under `runs/` and restores the previous lab saves.
If the test stops unexpectedly, check `runs/` for the previous saves and the game log.

| Check | Observation on the December 20 preset | Test action |
|---|---|---|
| Forest | The map displayed Kokiri Forest. | No write |
| Clock and sky flag | Time advanced. `HyruleField_ChangeENV` stayed false. | No write |
| Field map | The page displayed `???`. | Set only `IsVisitLocation.HyruleField`. OCR then read Hyrule Field. |
| Field music | After Saria, three samples showed no track. The map repair left the music unchanged. | Set only `HavePlayedEvent.Dm_HrlField_0000`. The bridge reported `BGM_HyruleField`. |

A second crossing after both repairs showed the map and the field track again.
A separate crossing that bypassed Saria already had music. The game reports the track name even with audio output off.
This test cannot confirm audible playback. It also leaves Windows, multiplayer delivery and the other [reported issues](update-review-2026-12-20.md) open.

## Dungeon access

Run `just lab generate 2026122042` to check a two-player room without a GPU or a game dump.
The generator uses the [test preset](../host/archipelago/lab.yaml) and a network-disabled container.
It mounts a [modified copy](../host/archipelago/accessible.py) of the pinned host world for this run alone.
It never publishes a room. The normal `just room-generate` command still uses the release version and publishes immediately.

The generator checks the actual entrance edges at each age during the shuffle.
It requires all 11 shuffled dungeons and the fixed castle. It checks both ages for the three destinations with two ages.
It also requires all eight boss events and victory.
After AP balances items, the generator starts with each player's starting inventory and collects reachable progression across both slots.
It rejects the seed if either player loses a route. The client keeps the same victory condition.

All 14 test rooms passed. Of 308 dungeon entrances, 210 changed destinations.
The lab also checked the return pair of each entrance. These checks cover AP logic.
A switch, collision or event in the game can still block a route.

## Test settings

The [0.38 options](https://github.com/TurtIeSocks/zootr-nx/blob/v0.38.0/ap/znx/data/options.json) let AP control more of the existing behavior.
Keep the Randomizer tab, colored keys and progress on Try Again. DeathLink stays off.

- `frogs: heart_pieces` keeps the Song of Storms and frog minigame checks. Choose `all` for five more song checks.
- `skip_epona_race: true` skips the race. Link still needs Epona's Song.
- `great_fairy_prices: fixed` and `great_fairy_price_fixed: 0` make Great Fairy offerings free.
- `blue_fire_arrows: true` lets Ice Arrows melt red ice. The generator can require this use for progression.

The test opens Jabu and excludes four additional checks from progression to protect the Goron and Kakariko events.
It leaves the Fire Temple chests in the pool for tests. See the [release precautions](update-review-2026-12-20.md#protect-the-checks-that-can-disappear).

## Prepare a private game

Run `just lab draft --warps` to review two player files. The draft uses only the names from the current room.
The [combined preset](../host/archipelago/game-three.yaml) adds two checks per shop and four merchant checks.
Each costs 10 rupees. It shuffles dungeon entrances and boss rooms in separate groups.
It keeps the overworld and spawns fixed. The nine Fire Temple cell chests join the list of checks that cannot hold progression.

Use `just lab generate 302608 --preset combined --warps` for a test with disposable names.
For headless play, use the same options with `just lab setup /path/to/game.nup --seed 302608 --player 1`.
Use `--player 2` for the other slot. Each player starts with an ocarina and a different warp song.
The lab checks both ages for an exit without an item requirement.
The default bridge needs six medallions. Alternatives are `--bridge every_boss` and `--bridge stones_and_medallions`.

Run `just lab candidate --warps` once for a fresh private room with the two player names.
Keep the original ZIP under the printed output path. Each run creates a different seed.
Only the host needs this archive. It includes spoilers. Use a copy in a separate folder for server tests.
Keep the test save and test credentials out of the live room.

### Two-player test on Linux

Two separate profiles ran the same candidate room through a local AP server.
Each client sent three opening checks. The server confirmed all six. Three items crossed between players.
The receiving clients reported the expected items. The server and both clients reloaded their saves without duplicate deliveries.
This test used the zootr client directly.
Kaeporal also downloaded both slots from a local file server and checked their installation and mod trust.

As a child, each player used the starting song and walked off the pad.
One landed at the Temple of Time and one at Lake Hylia.
Both returned to Link's house with **System → Y → Yes**. No second song was necessary.
Adult routes and dungeon completion have logic checks only. The Windows build still needs a play test.

## Inspect another issue

Start `just lab play` in one terminal. Use another terminal for the commands below.
These commands use the persistent lab save. Run setup again to archive the profile and start over.

```sh
just lab enter
just lab status
just lab shot before
just lab flags
just lab dev here
just lab press Minus
just lab shot menu
just lab press B
just lab stick 0 1 30
just lab shot after
just lab stop
```

Use `just lab dev --help` for the installed zootr commands.
Run `python3 -B -m unittest discover -s tools` to check the controls and generation rules without the game.
