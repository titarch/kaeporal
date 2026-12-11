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
- `serial` goes up by one at each publish. Kaeporal refuses a serial lower than the highest one it saw, so an old file
  cannot come back.
- `expires` stops an old file. The default is 14 days after the publish. A new publish sets a new date.

## Fixes

A fix is data, never a command line.

| Field | Meaning |
|---|---|
| `id` | A number, unique in the game |
| `note` | The text the guest sees when the fix applies |
| `once` | `true`: apply one time, then record it as done. `false`: apply each time the conditions are true |
| `when` | Conditions on game values: each `name` must have the value `is`. No conditions: always true |
| `do` | The steps, in order: `set` a game value, or `give` an item |

Kaeporal checks each value before it uses it:

| Part | Allowed |
|---|---|
| A game value name | Letters, digits, `_` and `.`, at most 128 characters |
| A value | Letters, digits, `_`, `.` and `-`, at most 64 characters |
| An item | An item actor name, as for gifts (`Item_`, `Obj_`, `TBox_`, `Armor_`, `Weapon_`) |
| A fix file | At most 200 fixes and 64 reads for each player |

A fix cannot run a program, use a path, read or write memory by address, or start a download.

## How the guest's kaeporal applies fixes

1. At the first start, kaeporal asks: "Let the host fix your game while you play?" The answer goes in `config.json`.
   With no, kaeporal ignores `fixes.json`.
2. Every 15 seconds, kaeporal downloads `fixes.json` and makes sure that the signature, the game, the serial and the date
   are correct.
3. Kaeporal applies fixes only while Link is in play (`zootr dev state`). It reads the `when` values for all the fixes
   in one request.
4. Before the first `once` fix of a session, kaeporal copies the save folder to `backups/<time>/`. It keeps the 10 newest
   copies.
5. After a `once` fix, kaeporal records its id in `fixes-done.json`. It never applies that id again in this game.
6. Kaeporal shows the note of each fix that it applies, and writes it in the log.

The field fix uses the same rules. Its repairs are rules that kaeporal carries, with `once: false`. A host fix can add
more rules without a new release.

Gifts become `give` fixes. `just give` publishes one.

## Live status

Every 30 seconds while the game runs, kaeporal sends a status to `POST /status/<player>` on the files server:

- the kaeporal version and the time
- the map and the age (`zootr dev state`)
- the values that `reads` names
- the last 30 kaeporal lines (redacted, as for logs)
- the fixes that it applied, and the errors

The files server keeps the newest status of each player in `host/room/logs/<player>/status.json`, at most 64 KB. The
status uses the log answer of the first start: a guest who said no to logs sends no status.

## Host commands

| Command | What it does |
|---|---|
| `just fix <player> set <name> <value> [when <name>=<value>]... [note "text"]` | Publishes a `once` fix |
| `just rule <player> set <name> <value> when <name>=<value>... [note "text"]` | Publishes a fix that applies each time |
| `just give <player> <item>` | Publishes a `give` fix |
| `just read <player> <name>...` | Adds values to the guest's status |
| `just peek <player>` | Shows the guest's newest status |
| `just fixes` | Lists the fixes of the current game |

## Limits

- The delay is about 15 seconds. A WebSocket can make it shorter, but it needs a connection that stays open through the
  tunnel.
- A `set` can damage a save. The signature, the checks, the guest's yes and the save copy limit that risk.
- Two players cannot use one name: the files server knows a player only by the name in the URL.
