"""Private Longshot test profile. The room server and the Kaeporal fix loop stay off."""

import argparse
import fcntl
import json
import os
import secrets
from pathlib import Path
import subprocess
import sys
import time
import zipfile

import lab_setup as setup_tools

ROOT = Path(__file__).resolve().parents[1]
LAB = ROOT / ".kaeporal-lab" / "game-four"
TOOLS = LAB / "tools"
PROFILE = LAB / "profile"
SOCKET = LAB / "control.sock"
CONFIG = TOOLS / "config.json"
BUILDER = TOOLS / "longshot-builder"
ZOOTR = TOOLS / "diagnostics/zootr"
PLAYER = TOOLS / "zootr"
DIAGNOSTICS = TOOLS / "diagnostics/config.json"
FLAGS = (
    "Step_Goto_HyruleCastle", "IsVisitLocation.KokiriForest", "IsVisitLocation.HyruleField",
    "HyruleField_ArriveEntrance", "HyruleField_ChangeENV", "HavePlayedEvent.Dm_HrlField_0000",
    "HavePlayedEvent.Dm_HrlField_0005", "HavePlayedEvent.Dm_HrlField_0010",
)


def environment():
    # Ignore inherited launch options, especially alternate save and bridge paths.
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("HOS_", "LONGSHOT_", "ZOOTR_", "RX_", "XDG_"))
           and k not in ("DISPLAY", "WAYLAND_DISPLAY", "CLAUDECODE")}
    home = LAB / "home"
    env.update(HOME=str(home), TMPDIR=str(LAB / "temp"), XDG_DATA_HOME=str(home / "data"),
               XDG_CACHE_HOME=str(home / "cache"), XDG_CONFIG_HOME=str(home / "config"),
               LONGSHOT_CACHE=str(LAB / "cache"), ZOOTR_CONFIG=str(CONFIG), RAYON_NUM_THREADS="8",
               HOS_HEADLESS="1", HOS_AUDIO="0", HOS_SANDBOX="1", HOS_CONTROL=str(SOCKET),
               HOS_CONTROL_MEM="rw", HOS_INPUT_EXCLUSIVE="1")
    return env


def run(*cmd, timeout=60):
    env = environment()
    if cmd[0] == ZOOTR:
        env["ZOOTR_CONFIG"] = str(DIAGNOSTICS)
    return subprocess.check_output(cmd, env=env, cwd=LAB, text=True, timeout=timeout).strip()


def builder(*args):
    return json.loads(run(BUILDER, "--profile", PROFILE, "--output", "json", *args))


def control(*args):
    return builder("mod", *args, "--socket", str(SOCKET))["result"]


def press(button, frames=5):
    control("press", button, "--frames", str(frames), "--exclusive")


def ready(status):
    game = status.get("game")
    return bool(game and game.get("map") and game["map"] == status.get("map")
                and not game.get("event", True) and not game.get("loading", True)
                and 0 <= status["frame"] - game["frame"] < 15 and not status["stalled"])


def enter(timeout=600):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        status = control("status")
        if ready(status):
            return status["map"]
        if status["state"] == "menu" or (status["game"] or {}).get("event"):
            press("A")
        time.sleep(1)
    raise RuntimeError("Timed out waiting for a controllable character")


def flags(names=FLAGS):
    reply = json.loads(run(ZOOTR, "flagmap", "--json", "live", *("state:" + n for n in names)))
    data = {}
    for value in reply["values"]:
        if value.get("error"):
            raise RuntimeError(value["error"])
        data[value["id"].removeprefix("state:")] = value["value"].strip('"')
    if set(data) != set(names):
        raise RuntimeError("Incomplete flag sample")
    return data


def capture(label):
    if not label.isascii() or not label.replace("-", "").replace("_", "").isalnum():
        raise ValueError("Use letters, digits, hyphens or underscores for the label")
    folder = LAB / "captures" / f"{time.time_ns()}-{label}"
    folder.mkdir(parents=True)
    state = control("status")
    shot = control("shot", str(folder / "game.png"), "--timeout", "15")
    data = {"status": state, "shot": shot, "png": str(folder / "game.png")}
    if ready(state):
        area = state["map"].removesuffix("_Child").removesuffix("_Adult")
        data["flags"] = flags(set(FLAGS) | {"IsVisitLocation." + area})
        data["clock"] = run(ZOOTR, "dev", "time")
    (folder / "state.json").write_text(json.dumps(data, indent=2))
    print(folder / "game.png", flush=True)
    return data


def wait_for(predicate, timeout=60):
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        state = control("status")
        if predicate(state):
            return state
        time.sleep(0.25)
    raise RuntimeError(f"Timed out waiting for game, last map {state.get('map')}")


def map_text(png):
    # The English UI renders a fixed layout in the bridge's 1280x720 captures.
    def read(box, *options, whitelist=""):
        crop = subprocess.check_output(["magick", png, "-crop", box, "+repage", "-colorspace",
                                        "gray", *options, "-resize", "300%", "png:-"], timeout=10)
        args = ["tesseract", "stdin", "stdout", "-l", "eng", "--psm", "7"]
        if whitelist:
            args.extend(["-c", "tessedit_char_whitelist=" + whitelist])
        return subprocess.check_output(args, input=crop, timeout=10, stderr=subprocess.PIPE).decode().strip()

    title = read("184x36+56+130", "-auto-level")
    for area in ("Kokiri Forest", "Hyrule Field"):
        if area in title:
            return area
    if read("60x30+610+370", "-threshold", "86%", "-negate", whitelist="?") == "???":
        return "???"
    return None


def map_page(label):
    press("Minus")
    time.sleep(1.3)
    # Quest updates can open Threads of Time even when Map was last selected.
    for i in range(4):
        data = capture(f"{label}-{i}")
        title = map_text(data["png"])
        if title:
            break
        press("R")
        time.sleep(1)
    else:
        raise RuntimeError(f"Cannot identify the map in {data['png']}")
    press("B")
    time.sleep(1)
    wait_for(ready)
    print(f"{label} reads {title}", flush=True)
    return title


def field_sample(label):
    state = wait_for(lambda s: ready(s) and s["map"] == "HyruleField_Child")
    time.sleep(2)
    data = capture(label)
    if "flags" not in data or data["status"]["map"] != state["map"]:
        raise RuntimeError("Lost control in the field")
    return {"clock": data["clock"], "music": data["status"]["game"].get("music"),
            "flags": data["flags"], "png": data["png"]}


def trial_flag(key):
    state = control("status")
    if not ready(state) or state["map"] != "HyruleField_Child" or flags()[key] != "false":
        raise RuntimeError(f"Unexpected state before {key}")
    run(ZOOTR, "set", "--", key, "true")
    if flags()[key] != "true":
        raise RuntimeError(f"Write failed for {key}")


def field_test():
    if enter() != "KokiriForest_Child":
        raise RuntimeError("Expected the forest on a fresh save")
    time.sleep(1)
    start = capture("start")
    if "flags" not in start or map_page("forest") != "Kokiri Forest":
        raise RuntimeError("Forest map failed")
    # Warp into the farewell trigger, then walk through the real exit.
    run(ZOOTR, "dev", "teleport", "KokiriForest_Child/LostWoodBridge_FrontOfHyruleField")
    wait_for(lambda s: ready(s) and s["game"]["pos"][0] < -124)
    gift = ("dev", "checked", "129299066248871900")
    if run(ZOOTR, *gift) != "false":
        raise RuntimeError("Expected a fresh Saria check")
    capture("before-saria")
    run(ZOOTR, "dev", "warp", "--", "-108.49,114.82,-38.35")
    wait_for(lambda s: (s.get("game") or {}).get("event"))
    enter(60)
    if run(ZOOTR, *gift) != "true":
        raise RuntimeError("Missed the Saria encounter")
    capture("after-saria")
    control("stick", "L", "0", "-1", "--frames", "337", "--exclusive")
    report = {"start": start["flags"], "arrival": field_sample("arrival")}
    time.sleep(4)
    report["settled"] = field_sample("settled")
    report["before"] = map_page("field-before")
    if report["before"] == "???":
        trial_flag("IsVisitLocation.HyruleField")
        report["after"] = map_page("field-after")
    report["final"] = field_sample("final")
    if all(report[stage]["music"] in ("", "BGM_Silence")
           for stage in ("arrival", "settled", "final")):
        trial_flag("HavePlayedEvent.Dm_HrlField_0000")
        time.sleep(4)
        report["music_test"] = field_sample("music-test")
    # Cross back and return without another dev command or flag change.
    control("stick", "L", "0", "-1", "--frames", "134", "--exclusive")
    wait_for(lambda s: ready(s) and s["map"] == "KokiriForest_Child")
    time.sleep(3)
    control("stick", "L", "0", "-1", "--frames", "112", "--exclusive")
    report["return"] = field_sample("return")
    report["map_on_return"] = map_page("field-return")
    result = Path(start["png"]).parent / "report.json"
    result.write_text(json.dumps(report, indent=2))
    print(result, flush=True)
    if report["arrival"]["clock"] == report["settled"]["clock"]:
        raise RuntimeError("Clock stopped")
    if report.get("after", report["before"]) != "Hyrule Field" or report["map_on_return"] != "Hyrule Field":
        raise RuntimeError("Field map failed")
    for stage in ("music_test", "return"):
        if stage in report and not (report[stage]["music"] or "").startswith("BGM_HyruleField"):
            raise RuntimeError(f"No field track at {stage}")
    print("Field clock advanced. Map and music passed after a second crossing.")


def escape_test():
    """Reproduce the adult GTG warp and the two Water Temple exits on the Market trial."""
    with zipfile.ZipFile(LAB / "slot.apznx") as slot:
        doors = json.loads(slot.read("seed.json"))["rolls"]["doors"]
    if "water-temple>hyrule-field=forest-temple>sacred-forest-meadow" not in doors:
        raise RuntimeError("Expected the Water Temple at Sacred Forest Meadow. Use Market 412906, player 1.")

    def arrive(area):
        # A first visit can queue a remote reward message above the new map.
        # Only advance dialogue once the game has actually reached this destination.
        wait_for(lambda s: s.get("map") == area and (s.get("game") or {}).get("map") == area
                 and not s["game"].get("loading", True))
        if enter(60) != area:
            raise RuntimeError(f"Unexpected transition on arrival in {area}")
        time.sleep(2)
        if not run(ZOOTR, "dev", "state").startswith(area + " as adult"):
            raise RuntimeError(f"Expected adult Link in {area}")

    def shot(name):
        control("shot", str(folder / (name + ".png")), "--timeout", "15")

    if enter() != "KokiriForest_Child":
        raise RuntimeError("Expected a fresh child start")
    folder = LAB / "captures" / f"{time.time_ns()}-escape"
    folder.mkdir(parents=True)
    print(folder, flush=True)
    time.sleep(3)
    run(ZOOTR, "dev", "teleport", "Market_Adult/Market_Entrance")
    arrive("Market_Adult")
    run(ZOOTR, "dev", "teleport", "GerudoTrainingGround/GerudoTrainingGround_FromGerudoFortress")
    arrive("GerudoTrainingGround")
    press("Plus")
    time.sleep(2)
    press("R")
    time.sleep(2)
    shot("gtg-system")
    press("Y")
    time.sleep(2)
    press("Down")
    time.sleep(1)
    shot("gtg-warp")
    press("A")
    arrive("Market_Adult")
    shot("gtg-return")
    print("GTG emergency warp reached the adult Market.", flush=True)

    run(ZOOTR, "dev", "teleport", "WaterTemple/WaterTemple_FromLakeHylia")
    arrive("WaterTemple")
    for item in ("zora-tunic", "iron-boots"):
        if "equipped" not in run(ZOOTR, "dev", "equip", item):
            raise RuntimeError(f"Could not equip {item}")
        time.sleep(2)
    time.sleep(3)
    for index, area in enumerate(("SacredForestMeadow_Adult", "WaterTemple", "SacredForestMeadow_Adult")):
        control("stick", "L", "0", "-1", "--frames", "215", "--exclusive")
        arrive(area)
        shot(f"crossing-{index}")
        print(f"Crossing {index + 1} reached {area}.", flush=True)

    # Equipping the boots leaves the cursor on Equipment, two tabs from System.
    press("Plus")
    time.sleep(2)
    for _ in range(2):
        press("R")
        time.sleep(1)
    shot("system")
    press("A")
    time.sleep(2)
    shot("save")
    press("Up")
    time.sleep(1)
    start = time.time_ns()
    press("A")
    time.sleep(5)
    shot("saved")
    if not any(f.stat().st_mtime_ns >= start and f.stat().st_size
               for f in PROFILE.glob("saves/save/*/*/progress.sav")):
        raise RuntimeError("No new save after the second exit")
    print("Manual save written after the second exit.")


def check_target():
    setup_tools.verify_install(LAB / "slot.apznx", TOOLS)
    target, = json.loads(CONFIG.read_text())["targets"]
    if (target["bridge"] != str(SOCKET) or target["mod_dir"] != str(PROFILE / "mods/zootr")
            or target.get("harness") or not Path(target["app"]).resolve(strict=True).is_relative_to(TOOLS)):
        raise ValueError("Invalid test target")
    diagnostics = json.loads(DIAGNOSTICS.read_text())
    if diagnostics != {**json.loads(CONFIG.read_text()), "targets": [{**target, "harness": True}]}:
        raise ValueError("Diagnostics target does not match the test profile")


def launch(trial=None):
    saves = PROFILE / "saves"
    archive = LAB / "runs" / str(time.time_ns())
    archive.mkdir(parents=True)
    if trial and saves.exists():
        saves.rename(archive / "previous")
    try:
        with (archive / "game.log").open("w") as log:
            process = subprocess.Popen([BUILDER, "play", "--profile", PROFILE, "--output", "text"],
                                       env=environment(), cwd=LAB, stdout=log, stderr=subprocess.STDOUT)
            try:
                if not trial:
                    if process.wait():
                        raise RuntimeError(f"Game failed. See {log.name}")
                    return
                end = time.monotonic() + 60
                while not SOCKET.exists():
                    if process.poll() is not None or time.monotonic() > end:
                        raise RuntimeError(f"Game failed to start. See {log.name}")
                    time.sleep(0.2)
                trial()
            finally:
                if process.poll() is None:
                    try:
                        control("quit")
                    finally:
                        process.wait(timeout=45)
    finally:
        if trial and not SOCKET.exists():
            if saves.exists():
                saves.rename(archive / "trial")
            if (archive / "previous").exists():
                (archive / "previous").rename(saves)


def setup_game(dump, seed, preset, bridge, warps, player):
    if not dump.is_file():
        raise ValueError("Expected a game dump file")
    if not ZOOTR.exists() or run(ZOOTR, "--version") != "zootr-cli 0.45.0":
        raise RuntimeError("Run python3 tools/build_diagnostics.py first")
    setup_tools.fetch_tools(BUILDER, PLAYER)
    slot = setup_tools.generate_room(LAB, seed, preset, bridge, warps, player)
    if PROFILE.exists():
        previous = LAB / "runs" / str(time.time_ns())
        previous.mkdir(parents=True)
        PROFILE.rename(previous / "profile")
    PROFILE.mkdir()
    mod = PROFILE / "mods/zootr"
    target = {"name": "kaeporal", "harness": False, "bridge": str(SOCKET), "mod_dir": str(mod)}
    config = {"game": str(dump), "picked": "kaeporal", "targets": [target]}
    target["app"] = str(TOOLS / "builds/default/longshot-game")
    CONFIG.write_text(json.dumps(config))
    run(PLAYER, "ap", "open", slot, "--mod-dir", mod, timeout=300)
    setup_tools.verify_install(slot, TOOLS)
    setup_tools.trust(PROFILE, builder("mod", "installed"))
    print("Building the test profile", flush=True)
    with (slot.parent / "build.log").open("w") as log:
        subprocess.run([BUILDER, "build", "--profile", PROFILE, "--game", dump, "--language", "en-US",
                        "--upscaler", "none", "--jobs", "12", "--prepare-shaders", "off", "--output", "text"],
                       cwd=LAB, env=environment(), stdout=log, stderr=subprocess.STDOUT, check=True)
    info = json.loads(run(BUILDER, "info", "--profile", PROFILE, "--output", "json"))
    folder = Path(info["build"]["folder"])
    target["app"] = str((folder / "longshot-game").resolve(strict=True))
    CONFIG.write_text(json.dumps(config))
    setup_tools.verify_install(slot, TOOLS)
    DIAGNOSTICS.write_text(json.dumps({**config, "targets": [{**target, "harness": True}]}))
    (LAB / "slot.apznx").write_bytes(slot.read_bytes())
    print("Profile ready")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="action", required=True)
    for action in ("play", "status", "enter", "stop", "smoke", "escape"):
        commands.add_parser(action)
    commands.add_parser("shot").add_argument("label")
    button = commands.add_parser("press")
    button.add_argument("button")
    button.add_argument("frames", type=int, nargs="?", default=5)
    stick = commands.add_parser("stick")
    stick.add_argument("direction", nargs=2, type=float)
    stick.add_argument("frames", type=int)
    dev = commands.add_parser("dev", add_help=False)
    dev.add_argument("-h", "--help", action="store_true")
    dev.add_argument("args", nargs=argparse.REMAINDER)
    commands.add_parser("flags").add_argument("names", nargs="*")
    generate = commands.add_parser("generate")
    generate.add_argument("seed", type=int)
    setup = commands.add_parser("setup")
    setup.add_argument("dump", type=Path)
    setup.add_argument("--seed", type=int, default=2026122042)
    setup.add_argument("--player", type=int, choices=(1, 2), default=1)
    draft = commands.add_parser("draft", help="Write two private player files without generating a game")
    candidate = commands.add_parser("candidate", help="Stage a fresh room with the local slot names. Never publish.")
    for command in (generate, setup, draft, candidate):
        command.add_argument("--preset", choices=setup_tools.PRESETS, default="baseline")
        command.add_argument("--bridge", choices=setup_tools.BRIDGES, default=setup_tools.BRIDGES[0])
        command.add_argument("--warps", action="store_true", help="One different warp song per starting inventory")
    draft.set_defaults(preset="souls-full")
    candidate.set_defaults(preset="souls-full")
    args = parser.parse_args()
    os.umask(0o077)
    if LAB.parent.is_symlink() or LAB.is_symlink():
        raise ValueError("The test folder must be a private directory")
    LAB.mkdir(parents=True, exist_ok=True, mode=0o700)
    if LAB.stat().st_mode & 0o077:
        raise ValueError("The test folder must have mode 0700")
    for folder in (TOOLS, LAB / "home", LAB / "temp"):
        folder.mkdir(exist_ok=True)
    if any(path.is_symlink() for path in (TOOLS, PROFILE, CONFIG, DIAGNOSTICS.parent, DIAGNOSTICS, SOCKET, LAB / "home", LAB / "temp")):
        raise ValueError("Use dedicated test paths without symbolic links")
    if args.action in ("setup", "generate", "play", "smoke", "escape"):
        lock = (LAB / "run.lock").open("a")
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        if SOCKET.exists():
            raise RuntimeError("The test socket is in use")
    if args.action == "draft":
        print(setup_tools.draft_players(LAB, ROOT / "host/room/players", args.preset, args.bridge, args.warps))
        return
    if args.action == "candidate":
        print(setup_tools.generate_room(LAB, secrets.randbits(63), args.preset, args.bridge, args.warps,
                                        source=ROOT / "host/room/players"))
        return
    if args.action not in ("generate", "setup"):
        check_target()
    if args.action == "status":
        print(json.dumps(control("status"), indent=2))
    elif args.action == "stop":
        control("quit")
    elif args.action == "enter":
        print(enter())
    elif args.action == "press":
        press(args.button, args.frames)
    elif args.action == "stick":
        control("stick", "L", *map(str, args.direction), "--frames", str(args.frames), "--exclusive")
    elif args.action == "shot":
        data = capture(args.label)
        print(data.get("flags", {}), data.get("clock", ""))
    elif args.action == "flags":
        print(json.dumps(flags(args.names or FLAGS), indent=2))
    elif args.action == "dev":
        print(run(ZOOTR, "dev", *(["--help"] if args.help or not args.args else args.args)))
    elif args.action == "generate":
        print(setup_tools.generate_room(LAB, args.seed, args.preset, args.bridge, args.warps))
    elif args.action == "setup":
        setup_game(args.dump.resolve(strict=True), args.seed, args.preset, args.bridge, args.warps, args.player)
    else:
        launch({"smoke": field_test, "escape": escape_test}.get(args.action))


if __name__ == "__main__":
    try:
        main()
    except (OSError, RuntimeError, ValueError, subprocess.SubprocessError) as exc:
        if isinstance(exc, subprocess.CalledProcessError) and exc.stdout:
            print(exc.stdout[-800:], file=sys.stderr)
        sys.exit(str(exc))
