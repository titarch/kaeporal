# Host fixes and live status

The host can repair a guest's game while the guest plays, and can see the guest's game state without a restart.
The guest's PC opens no port. Kaeporal pulls the fixes from the files server and pushes its status to it.

## Why

In the first game, a fix for the host took one command. A fix for a guest needed a new kaeporal release or a PowerShell
command that the guest typed. The guest's log came only when the game closed.

## Overview

```mermaid
flowchart LR
    H["host: just fix / just peek"] -- "signed fixes.json" --> F["kaeporal-files"]
    F -- "every 15 s" --> K["guest's kaeporal"]
    K -- "zootr set / give" --> G["guest's game"]
    K -- "status every 30 s" --> F
    F -- "status.json" --> H
```

## The fix file

The host's `kaeporal fix` commands keep the fixes in `host/room/fixes.json` and publish a signed copy as
`public/fixes.json`. The signature uses the key of `versions.json`. The private key stays on the host's PC, so a person
with the files password cannot publish fixes.

```json
{
  "v": 1,
  "game": "AP_86366645585164766815",
  "serial": 7,
  "expires": "2026-12-25T00:00:00Z",
  "players": {
    "clem": {
      "fixes": [
        {"id": 3, "note": "Ganon's tower lift", "once": true,
         "when": [{"name": "Step_Defeat_Ganon", "is": "Step03"}],
         "do": [{"op": "set", "name": "HavePlayedEvent.Dm_InsideGanonCastle_0090", "value": "true"}]}
      ],
      "reads": ["Step_Get_StoneOfFire", "IsGet.Item_Melody_StormSong"]
    }
  }
}
```

- `game` binds the file to one game. Kaeporal ignores a file for another game.
- `serial` goes up by one at each publish, also across games. Kaeporal refuses a serial lower than the highest one it
  saw in any game, so an old file cannot come back. If the host loses its store, `kaeporal fix` takes the serial and the
  fixes from the published file.
- `expires` stops an old file. The default is 14 days after the publish. A new publish sets a new date. Kaeporal
  examines the date at each check, also for a file that it downloaded before.

## Fixes

A fix is data, never a command line.

| Field | Meaning |
|---|---|
| `id` | A number, unique in the game |
| `note` | The text the guest sees when the fix applies |
| `once` | `true`: apply one time, then record it as done. `false`: apply each time the conditions are true |
| `when` | Conditions on game values: each `name` must have the value `is`. No conditions: always true |
| `do` | The steps, in order (see the next table) |

| Step | What it does | In a rule |
|---|---|---|
| `set NAME VALUE` | Sets a game value | Yes |
| `time HOUR` | Sets the clock to an hour, 0 to 23 | Yes |
| `give ITEM [COUNT]` | Gives an item | No: once only |
| `teleport MAP/SPOT` | Sends Link to a place (`zootr probe places` lists them) | No: once only |

A spot is the place where Link arrives through a door. For example, `KokiriForest_Adult/FrontDekuTree` is where Link
arrives from the Deku Tree, inside its fence, and the fence can be closed. Use the spot of a door that the guest can go
through again. A teleport is the last step of its fix. The next fixes wait for the next check.

A fix with a `give` or a `teleport` runs only while Link is free, and is recorded as done before it runs. If the game closes during the fix, the fix does
not run again, and the guest sees a message. The host can publish it again.

Kaeporal checks each value before it uses it:

| Part | Allowed |
|---|---|
| A game value name | Letters, digits, `_` and `.`, at most 128 characters |
| A value | Letters, digits, `_`, `.` and `-`, at most 64 characters |
| An item | An item actor name (`Item_`, `Obj_`, `TBox_`, `Armor_`, `Weapon_`, `Rando_` for a progressive item) |
| A place | `MAP/SPOT`: letters, digits and `_` on each side |
| A fix file | At most 200 fixes, 64 reads and 500 log lines for each player |

Kaeporal puts `--` before the values on the zootr command line, so a value is never an option. A fix cannot run a
program, use a path, read or write memory by address, or start a download.

## How the guest's kaeporal applies fixes

1. At the first start, kaeporal asks: "Let the host fix your game while you play?" The answer goes in `config.json`.
   With no, kaeporal ignores `fixes.json`.
2. Every 15 seconds, kaeporal downloads `fixes.json` and makes sure that the signature, the game, the serial and the date
   are correct.
3. Kaeporal applies fixes only while Link is in play (`zootr dev state`). It reads the `when` values for all the fixes
   in one request.
4. Before the first host fix of a session, kaeporal copies `saves/save` to `backups/<time>/`, through a temporary
   folder, so that a failed copy leaves no folder. It keeps the 10 newest copies. If a copy fails (for example, the game
   holds a file on Windows), kaeporal tries again after 2 minutes. It tells the guest after 3 failures and keeps
   waiting until the backup includes a nonempty `progress.sav`.
5. Kaeporal records each `once` id in `fixes-done.json`. For gifts and teleports, it records the id before acting.
   If recording fails, the action waits. If the game rejects an action after recording, check the guest's state
   before issuing a new id.
6. Kaeporal shows the note of each fix that it applies, and writes it in the log.

The field fix uses the same rules. Its repairs are rules that kaeporal carries, with `once: false`. Another built-in
rule sets the `IsVisitLocation` flag of the area where Link is. The game sets it on a normal arrival, but a shuffled door
(dungeon shuffle) does not, and then the map page of the area shows "???". A host fix can add
more rules without a new release.

With the 0.45 tools and both fixes and status sharing enabled, the launcher also reports two symptoms to the host.
It can flag Darunia dancing without the reward scene and a possible King Zora regression after diving.
Verify the location on AP and check the passage in game before intervening. The warnings never grant items or change quest steps.

Gifts become `give` fixes. `just give` publishes one.

## Live status

Every 30 seconds while the game runs, kaeporal sends a status to `POST /status/<player>` on the files server:

- the kaeporal version and the time
- the map and the age (`zootr dev state`), and where Link stands (`zootr dev here`)
- the values that `reads` names
- the last 30 kaeporal lines (redacted, as for logs)
- the fixes that it applied, and the errors
- the newest lines of the session log, when the host asks for them (`log N`, at most 500)

The files server keeps the newest status of each player in `host/room/logs/<player>/status.json`, at most 256 KB. The
status uses the log answer of the first start: a guest who said no to logs sends no status.

All the players share the files password, so a player can send a false status for another player. A status helps to
find a problem. It is not proof.

## Host commands

| Command | What it does |
|---|---|
| `just fix <player> <step>... [when <name>=<value>]... [note <text>]` | Publishes a `once` fix |
| `just rule <player> <step>... when <name>=<value>... [note <text>]` | Publishes a fix that applies each time |
| `just give <player> <item> [<note>]` | Publishes a `give` fix |
| `just fix-off <player> <id>` | Removes a fix. An applied `once` fix stays applied |
| `just read <player> <name>...` | Adds values to the guest's status |
| `just log-lines <player> <n>` | Puts the newest n log lines in the guest's status (0: none) |
| `just peek <player>` | Shows the guest's newest status and its age |
| `just fixes <player>` | Lists the guest's fixes in the current game |

## Limits

- The delay is about 15 seconds. A WebSocket can make it shorter, but it needs a connection that stays open through the
  tunnel.
- A `set` can damage a save. The signature, the checks, the guest's yes and the save copy limit that risk.
- Two players cannot use one name: the files server knows a player only by the name in the URL.
