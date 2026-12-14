# Possible work

Ideas for later. None of them is planned. Facts are as of 2026-12-11.

## Open problems after the update

kaeporal v0.2 uses zootr v0.33.0 and Longshot v4.1.0. A test on 2026-12-11 showed these problems:

- A zootr start never sets `IsVisitLocation.KokiriForest` and, with Met Zelda, `IsVisitLocation.HyruleField`. Without the first, every map page says "Unavailable right now". Without the second, the field's page says "???". kaeporal's field fix sets both. Tell zootr.
- Without `skip_cutscenes`, Hyrule Field still starts with no music and a fixed sun. zootr's `clock` does not start the clock. kaeporal's field fix repairs both. Tell zootr.
- The room does not send an item from a player's own world. Use `just give`.
- Darunia gives no check when Dodongo's Cavern opened before his dance.
- A song on a freestanding spot shows as a green rupee: a song has no model, so the stand-in keeps the spot's template (`standins/mod.rs`, v0.33.0 and `main` on 2026-12-11). Tell zootr.
- With dungeon shuffle, zootr's logic gives adult Link the Bottom of the Well door (`Bottom Of The Well Well Kakariko Side` in the adult Kakariko maps), but only a child fits through the hole at the well's bottom. A dungeon behind that door can need adult items that adult Link cannot bring. Use `teleport ForestTemple/ForestTemple` (or the dungeon's own spot). Tell zootr.
- With dungeon shuffle, the Fire sage quest can reach `MeetDarunia` before the rolling Goron stops (`SageOfFire_Step01_DaruniaJr_BombHit` false): `GC Rolling Goron as Adult` cannot be done. Seen after the Fire Temple was entered through another door. Tell zootr.
- Jabu-Jabu did not open his mouth for the fish after his dungeon was beaten through another door (Water quest at `Complete`). Setting `GaveFishToJabJab` and `JabJabOpenedMouth` opened him. Tell zootr.
- An item from a player's own world: `/send_location` marks the check, but the client does not give it. The admin `/send <player> <item>` (Archipelago name) gives it. Make `just recover` do both, and drop the need for `just give` there.
- The Water Temple's gate at the lake did not open for the Hookshot on its switch (adult, Iron Boots, Zora Tunic, on the lake bed). Dungeon shuffle was on, but this door led to the Water Temple itself, so the shuffle is likely not the cause. `teleport WaterTemple/WaterTemple_FromLakeHylia` was the workaround. Tell zootr.
- `LLR Deku Scrub Grotto` (child Hyrule Field, mouth at -36.4, 150.7, 290.7): zootr's data gives it `stones = []` and its scrubs `needs = "always"`, but a bomb rock covers the mouth. Logic can put a needed item behind explosives it does not ask for. Tell zootr.
- `OGC Great Fairy Reward` held the player's own Fire Arrows: the get text showed, but `IsGet.Item_Arrow_Fire` stayed false (the Bow was held). `zootr give Item_Arrow_Fire` fixed it. Tell zootr.
- `Fire Temple 1F Boss Key Chest`: zootr's logic reaches the Boss Key loop (Hammer pillar by the entrance) with no small key, but a locked door stands on that path. A seed can count on it before the key ring. Tell zootr.
- With dungeon shuffle, a Fire Temple beaten (Volvagia) before its Goron cells are opened frees the Gorons, and the cell chests never open: each chest's graph waits on a flag the freeing event sets (`#963cce38`, `#7defc137`, `#453a0d7e`, `#a5207b77`, `#4631d402`, `#7c6a945f`, `#0fa4811b`, `#20dc1f8a`). Setting the flags with a host fix opened them. Tell zootr.
- `zootr ap open` has no music option. A normal seed can shuffle music (`zootr shuffle --audio area=random`), but an Archipelago seed cannot (v0.33.0 and `main` on 2026-12-11). Ask zootr for `--audio` on `ap open`. Then kaeporal can pass the choice of each player.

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
