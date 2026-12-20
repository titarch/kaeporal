"""Build the host-only znx world with stricter dungeon placement checks."""

import hashlib
from pathlib import Path
import sys
import zipfile

WORLD_SHA256 = "67c4a4b40660302aa35db989ad77d3ec40f0174139651438051c919c3c300387"

# Insert these methods on ZnxWorld. Keep the client's goal and the slot format unchanged.
METHODS = '''
    def all_dungeons(self, state):
        """Check each front door in the actual graph, including both halves of Spirit."""
        if self.setting_values.get(doors.DUNGEONS, "off") == "off":
            return True
        for target, row in doors.DOORS.items():
            if row["kind"] != "into":
                continue
            for age in row["lands"]:
                # Check the landing edge itself. A side route to the same room is insufficient.
                landing = self.multiworld.get_region(f"to {target} ({age})", self.player)
                if not any(edge.can_reach(state) for edge in landing.exits):
                    return False
        return all(state.has(event["name"], self.player) for event in WORLD["events"]
                   if event["name"].startswith("Beat "))

    def pre_output(self):
        # AP 0.6.8 balances items after post_fill. Sweep actual placements after balancing.
        if self.setting_values.get(doors.DUNGEONS, "off") == "off":
            return
        import logging
        state = CollectionState(self.multiworld)
        state.sweep_for_advancements()
        if not self.all_dungeons(state) or not state.has(VICTORY, self.player):
            raise OptionError("Dungeon access failed after fill. Generate a different seed.")
        logging.info("Dungeon access verified after balancing for slot %s", self.player)
'''


def patch(source: Path, destination: Path):
    if hashlib.sha256(source.read_bytes()).hexdigest() != WORLD_SHA256:
        raise ValueError("This patch requires the official znx.apworld 0.38.0")
    anchor = "        return state.has(VICTORY, self.player)\n"
    with zipfile.ZipFile(source) as src, zipfile.ZipFile(destination, "x") as dst:
        for info in src.infolist():
            data = src.read(info)
            if info.filename == "znx/__init__.py":
                code = data.decode()
                if code.count(anchor) != 1 or "def pre_output(" in code:
                    raise ValueError("Unexpected znx world source")
                code = code.replace(anchor, anchor.rstrip() + " and self.all_dungeons(state)\n" + METHODS)
                compile(code, info.filename, "exec")
                data = code.encode()
            dst.writestr(info, data)


if __name__ == "__main__":
    patch(Path(sys.argv[1]), Path(sys.argv[2]))
