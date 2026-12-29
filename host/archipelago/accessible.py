"""Build the host-only znx world with stricter dungeon placement checks."""

import hashlib
import json
from pathlib import Path
import sys
import zipfile

WORLD_SHA256 = "45990545c23260605412ba6653477f142bca12c4124a9a6dfefe55fa54794d1f"

# In the supported preset the child Forest edge is false and child Water
# requires child Iron Boots. The other three dual-age dungeons need both routes.
ADULT_ONLY = ("sacred-forest-meadow>forest-temple", "hyrule-field>water-temple")
MARKET = ("market>market-bazaar", "market>market-potion-shop", "market>market-shooting-gallery",
          "market>bombchu-bowling", "market>bombchu-shop", "market>treasure-chest-game")


def required_ages(target, row):
    return {"adult"} if target in ADULT_ONLY else set(row["lands"])


def mixed_choices(doors, full=False):
    """Pair exteriors with interiors, even if the solver chooses the way back first."""
    kinds = {"into", "interior-into"}
    if full:
        kinds.update(("grotto-into", "boss-into"))
    fronts = [d for d, row in doors.items() if row["kind"] in kinds and not row["ganon"]]
    choices = {d: [] for src in fronts for d in (src, doors[src]["pair"])}
    for src in fronts:
        back = doors[src]["pair"]
        ages = {a for a, ways in doors[src]["leaves"].items()
                if any(w["rule"] is not False for w in ways)} & doors[back]["lands"].keys()
        for dst in fronts:
            if src == dst:
                continue
            ret = doors[dst]["pair"]
            possible = ages & doors[ret]["leaves"].keys()
            needed = required_ages(dst, doors[dst])
            if not possible & needed or (doors[dst]["kind"] == "into" and not needed <= possible):
                continue
            choices[src].append(dst)
            choices[ret].append(back)
    return choices


# Insert these methods on ZnxWorld. Keep the client's goal and the slot format unchanged.
METHODS = f'''
    def all_dungeons(self, state):
        """Check each front door in the actual graph, including both halves of Spirit."""
        if self.setting_values.get(doors.DUNGEONS, "off") == "off":
            return True
        for target, row in doors.DOORS.items():
            if self.setting_values.get("mixed-entrance-pools") and (
                    row["kind"] == "interior-into" or
                    (row["kind"] == "grotto-into" and self.setting_values.get("shuffle-grotto-entrances"))):
                returns = doors.DOORS[row["pair"]]["leaves"]
                if not any(edge.can_reach(state) for age in returns
                           for edge in self.multiworld.get_region(f"to {{target}} ({{age}})", self.player).exits):
                    return False
            if row["kind"] != "into":
                continue
            for age in row["lands"]:
                if age == "child" and target in {ADULT_ONLY!r}:
                    continue
                # Check the landing edge itself. A side route to the same room is insufficient.
                landing = self.multiworld.get_region(f"to {{target}} ({{age}})", self.player)
                if not any(edge.can_reach(state) for edge in landing.exits):
                    return False
        return all(state.has(event["name"], self.player) for event in WORLD["events"]
                   if event["name"].startswith("Beat "))

    def verify_routes(self):
        # AP 0.6.8 balances items after post_fill. Sweep actual placements after balancing.
        if self.setting_values.get(doors.DUNGEONS, "off") == "off":
            return
        import logging
        state = CollectionState(self.multiworld)
        state.sweep_for_advancements()
        if not self.all_dungeons(state) or not state.has(VICTORY, self.player):
            raise OptionError("Dungeon access failed after fill. Generate a different seed.")
        if self.setting_values.get("mixed-entrance-pools"):
            logging.info("Building access verified after balancing for slot %s", self.player)
            if self.setting_values.get("shuffle-grotto-entrances"):
                logging.info("Grotto access verified after balancing for slot %s", self.player)
        logging.info("Dungeon access verified after balancing for slot %s", self.player)
'''


# The solver may place the return first. Restrict both directions by the
# corresponding front door and keep every other interior explicitly paired.
LIMIT_MARKET = f'''
        if kind.startswith("interior-"):
            pool = {MARKET!r}

            def front(d):
                return DOORS[d]["pair"] if kind == "interior-out" else d

            if front(door) not in pool:
                return [door]
            return [t for t in same if front(t) in pool and t != door]
'''


def replace_once(code, old, new):
    if code.count(old) != 1:
        raise ValueError(f"Unexpected znx source near {old!r}")
    return code.replace(old, new)


def patch(source: Path, destination: Path, market=False, mixed=False, full=False):
    if full and not mixed:
        raise ValueError("Full shuffle requires mixed doors")
    if market and mixed:
        raise ValueError("Choose one interior shuffle")
    if hashlib.sha256(source.read_bytes()).hexdigest() != WORLD_SHA256:
        raise ValueError("This patch requires the official znx.apworld 0.45.0")
    with zipfile.ZipFile(source) as src, zipfile.ZipFile(destination, "x") as dst:
        if mixed:
            choices = mixed_choices(json.loads(src.read("znx/data/world.json"))["doors"], full)
        for info in src.infolist():
            data = src.read(info)
            if info.filename == "znx/__init__.py":
                code = replace_once(data.decode(), "while not state.has(VICTORY, self.player):",
                                    "while not (state.has(VICTORY, self.player) and self.all_dungeons(state)):")
                # Preserve the upstream pre_output that computes hints.
                anchor = "    def pre_output(self) -> None:"
                code = replace_once(code, anchor, METHODS + "\n" + anchor)
                anchor = "        values, reads = self.setting_values, stones.reads_way"
                code = replace_once(code, anchor, "        self.verify_routes()\n" + anchor)
            elif mixed and info.filename == "znx/doors.py":
                anchor = '        kind = DOORS[door]["kind"]'
                code = replace_once(data.decode(), anchor, '        if self.mixed:\n            return MIXED_CHOICES[door]\n' + anchor)
                code += f"\nMIXED_CHOICES = {choices!r}\n"
            elif market and info.filename == "znx/doors.py":
                anchor = '        same = [t for t in self.moved if self.mixed or DOORS[t]["kind"] == kind]'
                code = replace_once(data.decode(), anchor, anchor + LIMIT_MARKET)
            else:
                dst.writestr(info, data)
                continue
            compile(code, info.filename, "exec")
            dst.writestr(info, code.encode())


if __name__ == "__main__":
    patch(Path(sys.argv[1]), Path(sys.argv[2]))
