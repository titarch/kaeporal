# Possible work

Ideas for later. None of them is planned. Facts are as of 2026-12-11.

## Update zootr and Longshot

The pins are zootr v0.17.0 and the Longshot builder nightly-895. zootr v0.33.0 fixes these problems from the first game:

| Problem | Fixed in |
|---|---|
| With Trials "Done", the lift in Ganon's tower stays up | v0.19.0 |
| The windmill man gives no check when Link has the Song of Storms | v0.26.0 |
| After Met Zelda, the Hyrule Field clock, sky and music stay wrong (#624) | v0.31.0 |
| Adult Link cannot wear the Goron or Zora Tunic (zootr's hook, `341ea06d`) | v0.31.0 |

These problems are still open or not known to be fixed:

- The game's map screen says "Unavailable right now" everywhere (Longshot #3042, open on v4.1.0).
- The room does not send an item from a player's own world. Use `just give`.
- Darunia gives no check when Dodongo's Cavern opened before his dance.

Steps:

1. Change `versions.pins.json` to the zootr and Longshot versions of the day.
2. Change zootr in `host/archipelago/Dockerfile` to the same version.
3. Play a solo test seed. Make sure that zootr's code patch runs on the new Longshot.
4. Make sure that the four fixes above work in the game. Test the tunic first.
5. Keep the field fix and the gifts. The field fix does nothing on a save that is correct.

## OOTRR as a second randomizer

[OOTRR](https://github.com/ootrando/ootrr) is a different randomizer for the remake, with its own Archipelago world. On 2026-12-11 it had more users and more people than zootr:

| | OOTRR | zootr |
|---|---|---|
| Contributors | 5 regular | 1 |
| Release downloads | about 23,800 | about 1,200 |
| Change to the game | Game files only, no code patch | A code patch that Longshot recompiles |
| Archipelago client | Python, inside the Archipelago Launcher | Built into zootr |

OOTRR was not more stable. Its Archipelago support was experimental, and some checks could hold only the player's own items.

To support OOTRR next to zootr, kaeporal must:

1. Add `ootrr.apworld` to the room's Docker image.
2. On the player's PC, install the OOTRR app and build the mod with `ootrr ap-build`.
3. Run the OOTRR client. It needs Archipelago, so install Archipelago without a window, or port the client (about 780 lines of Python) to Go.
4. Do the field fix and the gifts again with `ootrr ap-bridge`, which reads and writes game values.

Estimate: several days, and then tests on Windows.

Try it in this order:

1. Play an OOTRR seed solo, with no change to kaeporal.
2. Play one two-player session with the Archipelago Launcher's OOTRR client, through our room.
3. If both are good, add OOTRR to kaeporal. Let each game pick zootr or OOTRR.
