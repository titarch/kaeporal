# kaeporal cheat sheet

Run the host commands from the repository folder. `just` lists every helper.

## Host: once

1. Install Docker, `just` and Go 1.27.
2. In Pangolin, make a site and two HTTP resources with SSO off:
   - `archipelago.<domain>` to `kaeporal-archipelago:38281`
   - `kaeporal.<domain>` to `kaeporal-files:38282`, with header auth on
3. Make the secret files. Git ignores them all.

   | File | What goes in it |
   |---|---|
   | `host/site/.env` | `PANGOLIN_ENDPOINT`, `SITE_ID` and `SITE_SECRET`, from the site's install page |
   | `host/files.auth` | `user:password`, the same as the files resource's header auth |
   | `host/room.env` | `ROOM_PASSWORD`, `ADMIN_PASSWORD` and `ROOM_URL=wss://archipelago.<domain>` |

4. Start the tunnel: `just site-up`. Make sure that Pangolin shows the site as Online.
5. Make the signing key: `go run ./cmd/kaeporal keygen`. Copy `~/.config/kaeporal/signing.key` into your password
   manager.

## Host: a new game

1. Put one options file for each player in `host/room/players/<name>.yaml`. Start from
   `host/archipelago/player.example.yaml`.
2. Generate and publish the game: `just room-generate`.
3. For a new player, make an invite: `go run ./cmd/kaeporal invite -files https://kaeporal.<domain> <name>`.
4. Send the player, privately: `host/invites/<name>.kaeporal-invite`, `kaeporal-windows-x64.exe` from the latest
   release, and `docs/player-guide.md`.

A new game replaces the old one. The players' kaeporal installs it at their next start.

To play the same game again from its start, run `just room-reset`, then `just up`. Every player must also start a new
file in the game: an old file still holds its checks. The reset keeps the old room save as `.apsave.<time>`.

## Host: each session

| Step | Command |
|---|---|
| Start the tunnel, the room and the files, then play | `just play` (`just up`, then `kaeporal`) |
| Play again | `kaeporal` (the first time: add your invite and your `.nup`) |
| See items and players | `just items`, or `just items-follow` to watch |
| Stop all of them | `just down` |

Start `just up` before a guest starts kaeporal: kaeporal reads the current game first. Do `just down` only after the
guests close their game: kaeporal sends their log at the end. `just room-up` and `just room-down` start and stop the
room and the files without the tunnel.

## Host: look at a problem

| What | Command |
|---|---|
| The room's full log | `just room-logs` |
| The tunnel's log and state | `just site-logs`, `just site-status` |
| The players' logs | `just logs`, then `just log <name>` |
| Test both routes | `just probe-serve`, then `just probe-check archipelago.<domain> kaeporal.<domain> "$(cat host/files.auth)"` |

## Host: a check that no player can get

Some checks cannot be reached in the game, or the client does not send them. The room can mark one as found.

1. Find the check's exact name in the spoiler (`unzip -p host/room/games/<game>.zip '*Spoiler*'`).
2. Mark it found: `just recover <player> <check name>`. The room sends its item to whoever owns the item.
3. If the item is for the same player, the room cannot send it: zootr's client takes no items from its own world. Give
   it in the player's game: `just give <player> <item actor>`. Get the actor name from `zootr items`. The player's
   kaeporal gives it once, about 15 seconds later, when Link is free. The player does not restart.

zootr-nx marks some checks impossible: no item that a player needs goes there, but the room lists them as missing. For
example, `KF Ledge Near Bridge Chest` is a copy of the Lost Woods chest, on a ledge with no floor. To clear one, run
`just recover <player> <check name>`.

## Host: fix a guest's game while they play

The fixes are signed with the key of `versions.json` ([how it works](host-fixes.md)). The guest's kaeporal applies a fix
about 15 seconds after you publish it, when Link is free, and shows its note.

| What | Command |
|---|---|
| Set a game value one time | `just fix <player> set <name> <value> [when <name>=<value>] note <text>` |
| Set a value each time a condition is true | `just rule <player> set <name> <value> when <name>=<value> note <text>` |
| Give an item one time | `just give <player> <item actor>` |
| Set the clock, or move a stuck Link | `just fix <player> time 7`, `just fix <player> teleport <MAP/SPOT>` |
| See the guest's game: map, age, place, kaeporal's last lines | `just peek <player>` |
| Add game values or log lines to that view | `just read <player> <name>...`, `just log-lines <player> 200` |
| List or remove fixes | `just fixes <player>`, `just fix-off <player> <id>` |

Before the first fix of a session, the guest's kaeporal copies the save folder to `backups/`.

## Host: release a new kaeporal

1. Tag the commit and push the tag: `git tag -a vX.Y.Z -m vX.Y.Z && git push origin vX.Y.Z`.
2. Wait until the release workflow publishes the release on GitHub.
3. Check out the tag, then sign: `git checkout vX.Y.Z && just release-versions vX.Y.Z && git checkout main`.
4. Commit and push the signed file: `git add versions.json && git commit -m "versions vX.Y.Z" && git push`.

To change the Longshot builder or zootr-nx, edit `versions.pins.json`. Then do step 3 and step 4 with the current tag.
Keep zootr-nx at the same version in `host/archipelago/Dockerfile`: `go test ./...` makes sure of it.

## Guest: the first start

1. Put `kaeporal.exe` and the invite in one folder.
2. Drag the invite and your `.nup` together onto `kaeporal.exe`.
3. If Windows shows "Windows protected your PC", click **More info**, then **Run anyway**.
4. Answer the log question.
5. Wait 10 to 45 minutes while kaeporal builds the game.

NOTE: Keep the `.nup` where it is. The game reads its files from it.

## Guest: each session

1. Double-click `kaeporal.exe`. The host must start the room first.
2. Play. Close the game when you stop.
3. Push Enter to close the kaeporal window.
