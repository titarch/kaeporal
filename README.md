# kaeporal

Kaeporal sets up and updates a two-player [Archipelago](https://archipelago.gg) game of Ocarina of Time (Switch 2) on
PC. It uses [Longshot](https://git.magicbean.dev/MagicBeanDev/Longshot) for the game and
[zootr-nx](https://github.com/TurtIeSocks/zootr-nx) for the randomizer. One player hosts. The other player drops their
game dump on `kaeporal.exe` once, then only double-clicks it.

**Nothing from the game leaves a PC.** Each player builds the game from their own dump. Kaeporal never sends a dump, a
built game or a seed's mod files. This repository holds code, version pins and patches only.

Quick reference: [docs/cheatsheet.md](docs/cheatsheet.md) for the host and the guest, and
[docs/player-guide.md](docs/player-guide.md) for the guest's first start.

Use the [headless test profile](docs/lab.md) to check a candidate version or reproduce a bug on Linux.

## The parts

```mermaid
flowchart LR
    subgraph GH["GitHub: titarch/kaeporal"]
        M["versions.json, signed<br/>kaeporal + builder + zootr, SHA-256 each"]
        A["Action<br/>builds kaeporal"]
        R["Releases<br/>kaeporal.exe, kaeporal (Linux)"]
        A --> R
    end
    LS["Longshot releases<br/>official longshot-builder"]
    ZR["zootr-nx releases"]

    subgraph VPS["VPS"]
        PG["Pangolin<br/>archipelago.domain, kaeporal.domain"]
    end

    subgraph HOST["host's PC"]
        subgraph NET["Docker network kaeporal"]
            NW["kaeporal-site<br/>Pangolin site"]
            AS["kaeporal-archipelago<br/>Archipelago server :38281"]
            FS["kaeporal-files<br/>active.json + slot files :38282"]
            NW --> AS & FS
        end
    end

    subgraph PC["each player's PC"]
        K["kaeporal"]
        D[("own game dump .nup")]
        B["longshot-builder<br/>official"]
        Z["zootr-nx"]
        GM["Longshot game"]
        K --> B & Z
        K -- "trust.json" --> B
        D --> B --> GM
        Z -- "seed mod + rebuild" --> GM
        Z <-- "bridge: HOS_CONTROL" --> GM
    end

    PG <-- "tunnel" --> NW
    K -- reads --> M
    K -- downloads --> R & LS & ZR
    K -- "active.json, own slot file" --> PG
    Z <-- "wss: checks + items" --> PG
```

`versions.json` names one Longshot builder and one zootr version for both players. Archipelago refuses a slot file
from another zootr version, so both players must use the same version.

The room runs on the host's PC. A Pangolin site connector links that PC to Pangolin on the VPS, so the host opens no
port at home. The players always play together, so the room only has to run while the host plays.

## What a double-click does

```mermaid
flowchart TD
    S([double-click kaeporal]) --> U{"kaeporal update<br/>in Releases?"}
    U -- yes --> U1[replace itself, start again] --> S
    U -- no --> V{"versions.json changed?"}
    V -- yes --> V1["download builder + zootr<br/>check SHA-256"] --> F
    V -- no --> F{"game built?"}
    F -- no --> F1["ask for the dump:<br/>drop the .nup on kaeporal"] --> F2["build the game<br/>longshot-builder build --profile"] --> RM
    F -- yes --> RM{"active.json:<br/>new room?"}
    RM -- yes --> RM1["get this player's slot file"] --> RM2["install the slot<br/>zootr ap open"] --> RM3["rebuild what changed<br/>longshot-builder update --profile"] --> PL
    RM -- no --> PL["start the game<br/>with the profile and the bridge"]
    PL --> C["connect zootr to the room"] --> E([play])
```

When the game ID changes, Kaeporal moves the old saves into `previous-games/` under its data folder.
It checks the installed slot before launch. If the room does not answer, Kaeporal stops and asks the host to start it.

## How the host starts a new game

```mermaid
flowchart LR
    Y["each player's options<br/>.yaml"] --> GEN["Archipelago Generate<br/>with znx.apworld"]
    GEN --> ZIP["multiworld .zip"]
    ZIP --> H["just room-generate<br/>kaeporal publish"]
    H --> AS["Archipelago server<br/>plays the new room"]
    H --> J["active.json + slot files<br/>served through Pangolin"]
    J -. "next start" .-> P1["host's kaeporal"]
    J -. "next start" .-> P2["other player's kaeporal"]
```

The host plays with the same kaeporal as the other player. Both players thus get the same versions and the same steps.

## How kaeporal builds and fixes the game

Kaeporal uses Longshot's official builder, checked by its SHA-256, and the sources that the builder carries. After it
installs a seed, kaeporal accepts the seed's code in the profile's `trust.json`. Longshot 4 leaves a mod's ExeFS patches
out of the build until the player accepts them, and zootr-nx needs its patch. Each seed has its own code hash, so
kaeporal accepts the code again for each new seed. Then `longshot-builder build` builds the game, and
`longshot-builder play` starts it with the control bridge on.

The official zootr CLI installs slots and connects to AP. From zootr 0.39 onward, Kaeporal uses a separate
developer CLI built from the same version for live diagnostics and [repairs](docs/host-fixes.md).
The two configurations point at the same game and bridge. Only the player CLI manages the installed slot.

Some starts skip the first arrival in Kokiri Forest or Hyrule Field, which can stop the clock or hide the map.
Kaeporal checks the arrival flags every 15 seconds and repairs missing values when the quest is complete.
The [0.45 trial](docs/update-review-2026-12-29.md) passed with cutscenes skipped and no intervention.

## The host's tunnel

`host/site/compose.yaml` runs Pangolin's site connector in Docker, on a private network named `kaeporal`. The connector
reaches only the containers on that network, not the host's other services. It also turns off Pangolin clients and
Pangolin SSH.

1. Copy `host/site/.env.example` to `host/site/.env`. Git ignores `.env`.
2. Fill in `PANGOLIN_ENDPOINT`, `SITE_ID` and `SITE_SECRET` from the site's install page in Pangolin.
3. Start the connector: `just site-up`. `just` lists the other helpers.

In Pangolin, the site needs two HTTP resources, with Pangolin's SSO turned off:

| Resource | Target | Access control |
|---|---|---|
| `archipelago.<domain>` | `kaeporal-archipelago:38281` | the room's password and admin password |
| `kaeporal.<domain>` | `kaeporal-files:38282` | Pangolin header auth (HTTP Basic) |

To test both routes before the real services exist, run `just probe-serve`, then
`just probe-check <room host> <files host> <user:pass>` in another shell.

## The room

The room is a second container, `kaeporal-archipelago`, on the same private network. Its image pins Archipelago and
zootr-nx's `znx.apworld` by SHA-256. It runs as a non-root user.

1. Copy `host/archipelago/player.example.yaml` into `host/room/players/`, once for each player. Set each `name`.
2. Run `just room-generate`. The new game goes into `host/room/games/`.
3. Run `just room-up`. The room and the files serve the newest game. `just room-down` stops both, and
   `just room-logs` shows the room's log.

`host/room.env` holds the join password, the admin password and `ROOM_URL`. Git ignores it and `host/room/`.

`just room-generate` also publishes the game: it writes `host/room/public/active.json` and each player's `.apznx`, and
removes the files of older games. The files container, `kaeporal-files`, serves that folder read-only behind
Pangolin's header auth. It runs `kaeporal serve`: GET and HEAD only, no folder listings, no cache.

## Releasing

1. Tag a commit `vX.Y.Z` and push the tag. The `release` workflow tests the code, builds kaeporal for Windows and
   Linux, and publishes the release with its `SHA256SUMS`. It also builds the diagnostics CLI for both platforms
   and includes the corresponding upstream source archive and license.
2. Check out the tag and review both diagnostics builds. The signing command takes their hashes from the release.
   Run `just release-versions vX.Y.Z`, or `just release-versions vX.Y.Z ""` for the first release.
   The command rebuilds both Go launchers locally and checks that their hashes match the release's `SHA256SUMS`.
   It combines the release hashes with `versions.pins.json` and signs `versions.json` with the host's key.
3. Commit `versions.json` and push it. Both kaeporals update themselves at their next start.

To change the Longshot builder or zootr-nx, edit `versions.pins.json` with the upstream hashes.
A new zootr version also needs the matching source commit in `tools/build_diagnostics.py` and a new release tag.
Align the host world in `host/archipelago/Dockerfile`, the [lab](docs/lab.md) and both clients before starting a new room.

`go test ./...` checks that the workflow and the local check use the same Go version and build flags.

## Security

- **The host signs `versions.json` offline** with an Ed25519 key that never leaves the host's PC (`kaeporal keygen`,
  `kaeporal sign`). The signature is the file's first line. Kaeporal refuses a `versions.json` without a valid
  signature, so a stolen GitHub account cannot push code to a player's PC.
- **The host signs only what they built.** Before signing, `kaeporal versions` builds both programs again with the
  official Go toolchain and compares them with the release byte for byte, so a changed release cannot get signed.
- **`versions.json` pins each download by SHA-256**, kaeporal's own updates included. Its `serial` only goes up: each
  PC keeps the highest it saw and refuses an older file, so old signed files cannot force a downgrade. Kaeporal updates
  itself only to a newer version.
- **The tunnel reaches the containers only.** The site connector has no host network, so a compromised Pangolin
  instance cannot reach the host's other services.
- **The room container cannot touch what players download.** It sees only `games/` (read-write) and `players/`
  (read-only), not `public/`.
- **The room has two passwords**: one to join, one for admin commands. It runs as a non-root user, only while the
  players play, and only over `wss://`.
- **The files need header auth.** Kaeporal downloads only from the invite's host, over https, and refuses a redirect
  to http. It treats `active.json` as data: it checks the game name, the slot path and each slot's SHA-256.
- **Secrets stay local.** Git ignores `host/site/.env`, `host/files.auth`, `host/room.env`, `host/invites/`, invites
  and keys. Kaeporal hides the room password in its log.
- **Known limit:** the containers run as uid 1000, so the host's user must be uid 1000.

## Player logs

At its first start, kaeporal asks the player whether to send their session logs to the host (yes by default). If they
agree, each run's log goes to `kaeporal.<domain>/logs/<player>` at the end of the run, also after an error. Kaeporal
writes the home folder as `~` first, so the user name does not leave the PC. The log never holds the invite's
credentials, and the room password shows as `***`.

The files container stores the logs in `host/room/logs/<player>/`, apart from `public/`, and keeps the newest 20 per
player, at most 20 MB each. It takes logs only from the players of the current `active.json`, and it never serves
them. `just logs` lists the newest logs, and `just log <player>` shows the newest one of that player.

## Open questions

Tested: `wss://` through Pangolin works, and the room needs no `znx.apworld` (the game carries its data). The
zootr-nx client connects and sends checks (Linux). On 2026-12-11, zootr-nx v0.33.0 and Longshot v4.1.0 built and
played on Linux with no change to Longshot's sources.


- Does SmartScreen block the unsigned `kaeporal.exe`, or only warn?
