"""Generate two test slots and prepare the isolated Linux profile."""

import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import zipfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "host" / "archipelago"))
import accessible

ZNX = "https://github.com/TurtIeSocks/zootr-nx/releases/download/v0.45.0/"
LONGSHOT = "https://git.magicbean.dev/MagicBeanDev/Longshot/releases/download/v4.3.1/"
BUILDER_SHA = "38838335229dc72d589cb488c5241b89840b16e918bc5cfaab7ec64ddbb80508"
TAR_SHA = "2db65ca95eb22f243fa9b4b5161dda66fc633bbe764e0e84087ffd8c02ac52ef"
CLI_SHA = "e4a554ae50a5787ae2583d7e50e4c2215a051b3f95ae26e78ad2df7ae1ba991d"
MIXED = ("souls", "souls-full", "hunt")
PRESETS = ("baseline", "market", "combined", "shops", "bosses", "ages", *MIXED)
BRIDGES = ("six_medallions", "every_boss", "stones_and_medallions")
WARPS = ("Prelude of Light", "Serenade of Water")


def check(path, digest):
    with path.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != digest:
            raise ValueError(f"Unexpected checksum for {path}")


def download(path, url, digest):
    if not path.exists():
        with tempfile.TemporaryDirectory(dir=path.parent) as tmp:
            part = Path(tmp) / path.name
            subprocess.run(["curl", "-qfsSL", "--proto", "=https", "--max-time", "300",
                            "--retry", "2", "-o", part, url], check=True)
            check(part, digest)
            part.rename(path)
    check(path, digest)


def player_template(preset, bridge):
    root = Path(accessible.__file__).parent
    template = (root / "lab.yaml").read_text()
    if preset == "baseline" and bridge == BRIDGES[0]:
        return template, {}
    import yaml

    player = yaml.safe_load(template)
    options = player[player["game"]]
    changes = {"rainbow_bridge": bridge}
    if preset != "baseline":
        extra = yaml.safe_load((root / "game-three.yaml").read_text())
        changes.update(extra["shared"])
        changes.update(extra["presets"][preset])
    for key, value in changes.items():
        if key in ("exclude_locations", "skipped_cutscenes"):
            options[key].extend(value)
        else:
            options[key] = value
    return yaml.safe_dump(player, sort_keys=False), changes


def player_file(template, number, name, warps):
    if not warps and name == f"Test{number}":
        return template.replace("{slot}", str(number))
    import yaml

    player = yaml.safe_load(template)
    player["name"] = name
    if warps:
        inventory = player[player["game"]]["start_inventory_from_pool"]
        inventory[WARPS[number - 1]] = 1
    return yaml.safe_dump(player, sort_keys=False)


def slot_names(source):
    import yaml

    players = [yaml.safe_load(p.read_text()) for p in sorted(source.glob("*.yaml"))]
    names = [p["name"] for p in players]
    if (len(players) != 2 or any(p["game"] != "Ocarina of Time (znx)" for p in players)
            or not all(isinstance(n, str) and n.strip() for n in names) or len(set(names)) != 2):
        raise ValueError("Expected two distinct znx players")
    return names


def draft_players(lab, source, preset, bridge, warps=False):
    """Write a private copy for review. Only the two slot names come from the old room."""
    template, _ = player_template(preset, bridge)
    names = slot_names(source)
    marker = "-warps" if warps else ""
    folder = Path(tempfile.mkdtemp(prefix=f"draft-{preset}{marker}-{bridge}-", dir=lab))
    for i, name in enumerate(names, 1):
        data = player_file(template, i, name, warps)
        (folder / f"player{i}.yaml").write_text(data)
    return folder


def expected_settings(changes, options):
    # Check that AP actually exported the requested values, including the individual set toggles.
    expected = {}
    for name, value in changes.items():
        if name == "exclude_locations":
            continue
        key = name.replace("_", "-")
        entry = options[key]
        if entry["kind"] == "set":
            by_label = {o["label"]: o["id"] for o in entry["options"]}
            for label in value:
                expected[by_label[label]] = True
        elif entry["kind"] == "choice":
            expected[key] = {o["name"]: o["id"] for o in entry["options"]}[str(value)]
        else:
            expected[key] = value
    return expected


def chain_lengths(pins, entrances, bosses):
    """Follow a dungeon's boss door to the next destination. Keep paired returns out of the walk."""
    onward = {door.split(">", 1)[0]: door for door in bosses}
    seen = set()
    lengths = []
    for door in entrances - bosses:
        depth = 0
        while True:
            target = pins[door]
            name = target.split(">", 1)[1].split("@", 1)[0]
            if name not in onward:
                break
            door = onward[name]
            if door in seen:
                raise ValueError("Repeated dungeon in entrance chain")
            seen.add(door)
            depth += 1
        lengths.append(depth)
    if seen != bosses:
        raise ValueError("Dungeon chain has no outside entrance")
    return lengths


def check_slot(seed, doors, expected=None):
    settings = seed["settings"]
    required = {"shuffle-dungeon-entrances": "on", "shuffle-boss-entrances": "off",
                "mixed-entrance-pools": False, "decoupled-entrances": False,
                "shuffle-overworld-entrances": False, "shuffle-interior-entrances": False,
                "shuffle-grotto-entrances": False, "shuffle-owl-drops": False, "shuffle-warp-songs": False,
                "keys": "anywhere", "key-rings": "on", "boss-keys": "anywhere",
                "open-forest": "open", "dungeon-rewards": "anywhere", "shuffle-spawns": False, "starting-age": "child",
                "lock-overworld-doors": False, "frogs": "heart-pieces", "cows": False,
                "ganons-trials": "all-six", "ganons-boss-key": "keys",
                "great-fairy-prices": "fixed", "great-fairy-price-fixed": 0,
                "skip-epona-race": True, "blue-fire-arrows": True, "key-colors": True,
                "randomizer-tab": True, "keep-progress": True, "jabu-open": True}
    required.update(expected or {})
    for key, value in required.items():
        if settings[key] != value:
            raise ValueError(f"Unexpected test option {key}")
    fronts = {d for d, row in doors.items() if row["kind"] == "into" and not row["ganon"]}
    shuffle_bosses = settings["shuffle-boss-entrances"] == "on"
    bosses = {d for d, row in doors.items() if shuffle_bosses and row["kind"] == "boss-into"}
    buildings = settings["shuffle-interior-entrances"]
    mixed = settings["mixed-entrance-pools"]
    interiors = {d for d, row in doors.items() if buildings and row["kind"] == "interior-into"}
    full = settings["shuffle-grotto-entrances"]
    grottos = {d for d, row in doors.items() if full and row["kind"] == "grotto-into"}
    pairs = seed["rolls"]["doors"]
    pins = dict(pin.split("=", 1) for pin in pairs)
    entrances = fronts | interiors | bosses | grottos
    pools = [entrances] if mixed else [fronts, interiors, bosses, grottos]
    if (len(fronts) != 11 or len(bosses) != (8 if shuffle_bosses else 0) or len(pairs) != len(pins)
            or len(interiors) != (29 if buildings else 0)
            or len(grottos) != (33 if full else 0)
            or set(pins) != entrances | {doors[d]["pair"] for d in entrances}
            or any({pins[d] for d in pool} != pool for pool in pools)):
        raise ValueError("Incomplete dungeon shuffle")
    if mixed:
        choices = accessible.mixed_choices(doors, full)
        if any(dst not in choices[src] for src, dst in pins.items()):
            raise ValueError("Invalid mixed entrance or return")
        count = sum(pins[d] in fronts for d in interiors)
        if not count and not full:
            raise ValueError("No buildings and dungeons traded places")
        print(f"Slot {seed['player']}: {count} buildings lead to dungeons.")
        if full:
            lengths = chain_lengths(pins, entrances, bosses)
            direct = sum(pins[d] in bosses for d in entrances - bosses)
            if not direct:
                raise ValueError("No boss rooms outside dungeons")
            print(f"Boss rooms behind exterior doors: {direct}. "
                  f"Most consecutive dungeon boss doors: {max(lengths)}.")
    elif buildings and {d for d in interiors if pins[d] != d} != set(accessible.MARKET):
        raise ValueError("Unexpected Market door shuffle")
    for src in entrances:
        dst = pins[src]
        if pins[doors[dst]["pair"]] != doors[src]["pair"]:
            raise ValueError("A return route changed")
        # Boss rooms only need one valid age. The host checks all eight defeat events.
        allowed = {age for age, edges in doors[src]["leaves"].items()
                   if any(edge["rule"] is not False for edge in edges)}
        ages = accessible.required_ages(dst, doors[dst])
        if not ages & allowed or (dst in fronts and not ages <= allowed):
            raise ValueError("An entrance is unavailable at the required age")
    return sum(pins[d] != d for d in fronts)


def check_sales(seed, placements, sales):
    prices = seed["rolls"]["prices"]
    settings = seed["settings"]
    offers = {"shop": [], "merchant": [], "great-fairy": []}
    for key in placements.keys() & sales.keys():
        seller = sales[key]["seller"]
        if seller in offers:
            offers[seller].append(prices[key])
    if offers["great-fairy"] != [0] * 6:
        raise ValueError("Expected six free Great Fairies")
    if settings["shopsanity"] and offers["shop"] != [settings["shop-price-fixed"]] * (8 * int(settings["shop-slots"])):
        raise ValueError("Unexpected shop prices or number of checks")
    if settings["merchants"] and offers["merchant"] != [settings["merchant-price-fixed"]] * 4:
        raise ValueError("Unexpected merchant prices or number of checks")


def check_warp_exits(world):
    """Require a normal exit with no item condition, independent of the menu warp."""
    for age in ("child", "adult"):
        for key, song, area, door, target in (
            ("light-prelude", "Prelude of Light", "market", "market>hyrule-field", "hyrule-field"),
            ("water-serenade", "Serenade of Water", "hyrule-field", "hyrule-field>kakariko-village", "kakariko-village"),
        ):
            start = f"{area}-{age}"
            group, = [g for g in world["warps"] if g["setting"] == "shuffle-warp-songs"]
            arrival = group["warps"][key][age]
            rule = world["rules"][arrival["rule"]["ref"]]
            if (arrival["from"] != f"anywhere-{age}" or arrival["to"] != start
                    or not any(song in part.get("items", ()) for part in rule["all"])):
                raise ValueError(f"Unknown warp landing for {song}")
            exits = world["doors"][door]["vanilla"]
            if not any(e["from"] == start and e["to"] == f"{target}-{age}" and e["rule"] is True for e in exits):
                raise ValueError(f"No unconditional {age} exit for {song}")


def check_shuffled_warps(world, rolls):
    songs, owls = world["warps"]
    pins = rolls["warps"]
    areas = {s["spawn"]: s["area"] for s in world["spawns"]["starts"] if s["age"] == "child"}
    taken = set()
    for kind, group in (("songs", songs), ("owls", owls)):
        if set(pins[kind]) != set(group["warps"]):
            raise ValueError("Missing or unexpected warp")
        for pin in pins[kind].values():
            landing = pin if kind == "songs" else {"child": pin}
            if landing not in group["landings"] or areas[landing["child"]] in taken:
                raise ValueError("Invalid or repeated warp area")
            taken.add(areas[landing["child"]])


def audit(room, world, changes=None, warps=False, player=1, names=("Test1", "Test2")):
    with zipfile.ZipFile(world) as z:
        data = json.loads(z.read("znx/data/world.json"))
        doors = data["doors"]
        sales = data["priced"]["sales"]
        options = json.loads(z.read("znx/data/options.json"))
        items = {i["name"]: i["id"] for i in json.loads(z.read("znx/data/items.json"))}
        warp_ids = {i: items[song] for i, song in enumerate(WARPS, 1)}
    shuffled = (changes or {}).get("shuffle_warp_songs", False)
    if warps and not shuffled:
        check_warp_exits(data)
    expected = expected_settings(changes or {}, {entry["id"]: entry for entry in options})
    with zipfile.ZipFile(room) as z:
        slots = [z.read(name) for name in z.namelist() if name.endswith(".apznx")]
    players = {}
    changed = 0
    counts = []
    for slot_data in slots:
        with zipfile.ZipFile(io.BytesIO(slot_data)) as z:
            seed = json.loads(z.read("seed.json"))
            placements = json.loads(z.read("placements.json"))
            counts.append(len(placements))
        changed += check_slot(seed, doors, expected)
        if shuffled:
            check_shuffled_warps(data, seed["rolls"])
        check_sales(seed, placements, sales)
        if warps:
            owner = seed["player"]
            if (seed["slot"] != names[owner - 1] or seed["start"].count(warp_ids[owner]) != 1
                    or warp_ids[3 - owner] in seed["start"] or items["Progressive Ocarina"] not in seed["start"]):
                raise ValueError("Unexpected starting songs")
            for entry in placements.values():
                reward = entry.get("foreign", {})
                if entry.get("own", reward.get("id")) == warp_ids[reward.get("player", owner)]:
                    raise ValueError("A starting warp also appeared in the item pool")
        players[seed["slot"]] = slot_data
    if len(slots) != 2 or set(players) != set(names):
        raise ValueError("Unexpected test room")
    print(f"Checks per player: {sorted(counts)}")
    return players[names[player - 1]], changed


def generate_room(lab, seed, preset="baseline", bridge=BRIDGES[0], warps=False, player=1, source=None):
    world = lab / "tools" / "znx.apworld"
    download(world, ZNX + "znx.apworld", accessible.WORLD_SHA256)
    marker = "-warps" if warps else ""
    prefix = "candidate-" if source else ""
    names = slot_names(source) if source else ("Test1", "Test2")
    folder = Path(tempfile.mkdtemp(prefix=f"{prefix}{preset}{marker}-{seed}-", dir=lab))
    patched = folder / "znx.apworld"
    accessible.patch(world, patched, market=preset == "market", mixed=preset in MIXED, full=preset == "souls-full")
    players = folder / "players"
    output = folder / "output"
    players.mkdir()
    output.mkdir()
    template, changes = player_template(preset, bridge)
    for slot, name in enumerate(names, 1):
        (players / f"test{slot}.yaml").write_text(player_file(template, slot, name, warps))
    log = folder / "generate.log"
    print(f"Generating in {folder}", flush=True)
    with log.open("w") as file:
        subprocess.run(["docker", "run", "--pull=never", "--rm", "--network", "none",
                        "--cap-drop=ALL", "--security-opt=no-new-privileges", "--pids-limit=160",
                        "--memory=3g", "--cpus=3", "--user", f"{os.getuid()}:{os.getgid()}",
                        "-v", f"{patched}:/opt/Archipelago/custom_worlds/znx.apworld:ro",
                        "-v", f"{players}:/players:ro", "-v", f"{output}:/output:rw",
                        "--entrypoint", "./ArchipelagoGenerate", "kaeporal-archipelago",
                        "--player_files_path", "/players", "--outputpath", "/output", "--seed", str(seed)],
                       check=True, stdout=file, stderr=subprocess.STDOUT, timeout=300)
    messages = log.read_text()
    checks = ("Dungeon", "Building") if preset in MIXED else ("Dungeon",)
    if preset == "souls-full":
        checks += ("Grotto",)
    if "Archipelago (0.6.8)" not in messages or any(
        f"{check} access verified after balancing for slot {n}" not in messages for n in (1, 2) for check in checks
    ):
        raise RuntimeError(f"Missing generation checks in {log}")
    room, = output.glob("AP_*.zip")
    data, changed = audit(room, world, changes, warps, player, names)
    if source:
        print("Both slots passed. The room remains private.")
        return room
    print(f"Both players passed. {changed} of 22 entrances changed.")
    path = folder / "slot.apznx"
    path.write_bytes(data)
    return path


def fetch_tools(builder, zootr):
    download(builder, LONGSHOT + "longshot-builder-v4.3.1-linux-x64", BUILDER_SHA)
    archive = zootr.with_suffix(".tar.gz")
    download(archive, ZNX + "zootr-linux-x86_64.tar.gz", TAR_SHA)
    if not zootr.exists():
        with tarfile.open(archive) as tar:
            zootr.write_bytes(tar.extractfile("zootr").read())
    check(zootr, CLI_SHA)
    for tool in (builder, zootr):
        tool.chmod(0o700)


def verify_install(slot, tools):
    with zipfile.ZipFile(slot) as z:
        seed = json.loads(z.read("seed.json"))
    history = json.loads((tools / "history/index.json").read_text())
    entry, = [e for e in history["entries"] if e["id"] == history["installed"]]
    record = entry["extras"]["ap"]
    if (history["installed_by"] != "0.45.0" or record["world_version"] != "0.45.0"
            or record["compat"] != 15 or record["server"]
            or any(record[key] != seed[key] for key in ("seed", "player", "slot", "settings"))
            or record["rolls"] != {"spawns": None, "warps": None, **seed["rolls"]}):
        raise ValueError("The installed test slot does not match the generated seed")


def trust(profile, discovery):
    mod, = [m for m in discovery["result"]["mods"] if m["id"] == "local/zootr"]
    if (mod["manifest"] or not mod["code_hash"]
            or Path(mod["folder"]) != profile / "mods/zootr"):
        raise ValueError("Unexpected mod in the test profile")
    origin = "content:sha256:" + hashlib.sha256(b"").hexdigest()
    data = {"mods": [{"id": mod["id"], "from": origin, "accepted": mod["code_hash"]}]}
    (profile / "trust.json").write_text(json.dumps(data))
