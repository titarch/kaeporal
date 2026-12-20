"""Tests for the lab controls and generation checks. No GPU or game files needed."""

import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import lab
import lab_setup
from lab_setup import accessible


class LabTests(unittest.TestCase):
    def test_candidate(self):
        import yaml

        template, _ = lab_setup.player_template("combined", "every_boss")
        for i, song in enumerate(lab_setup.WARPS, 1):
            player = yaml.safe_load(lab_setup.player_file(template, i, f"Test{i}", True))
            o = player[player["game"]]
            self.assertEqual(o["shuffle_boss_entrances"], "on")
            self.assertEqual(o["shuffle_dungeon_entrances"], "on")
            self.assertFalse(o.get("shuffle_overworld_entrances"))
            self.assertFalse(o.get("cows"))
            self.assertEqual(o["frogs"], "heart_pieces")
            self.assertEqual(o["shop_slots"], 2)
            self.assertEqual(o["rainbow_bridge"], "every_boss")
            self.assertEqual(o["ganons_trials"], "all_six")
            self.assertEqual(set(lab_setup.WARPS) & set(o["start_inventory_from_pool"]), {song})
            self.assertEqual(len(set(o["exclude_locations"])), 19)
            self.assertEqual(len(set(o["skipped_cutscenes"])), 4)

    def test_isolation(self):
        with patch.dict("os.environ", {"DISPLAY": ":1", "HOS_SAVE": "/real", "ZOOTR_CONFIG": "/real"}):
            env = lab.environment()
        self.assertNotIn("DISPLAY", env)
        self.assertNotIn("HOS_SAVE", env)
        self.assertEqual(env["HOS_HEADLESS"], "1")
        for key in ("HOME", "HOS_CONTROL", "ZOOTR_CONFIG", "LONGSHOT_CACHE"):
            self.assertTrue(Path(env[key]).is_relative_to(lab.LAB))

    def test_stale_status(self):
        s = dict(stalled=False, frame=100, map="A", game={})
        for game in (None, {}, {"event": True}, {"frame": 45, "map": "A", "loading": False, "event": False}):
            self.assertFalse(lab.ready(dict(s, game=game)))
        s["game"] = dict(frame=99, map="A", event=False, loading=False)
        self.assertTrue(lab.ready(s))
        self.assertFalse(lab.ready(dict(s, map="B")))

    def test_failed_flags(self):
        with patch.object(lab, "run", return_value=json.dumps({"values": []})):
            with self.assertRaises(RuntimeError):
                lab.flags()

    def test_do_not_write_during_event(self):
        s = {"map": "HyruleField_Child", "game": {"event": True}}
        with patch.object(lab, "control", return_value=s), patch.object(lab, "run") as zootr:
            with self.assertRaises(RuntimeError):
                lab.trial_flag("IsVisitLocation.HyruleField")
            zootr.assert_not_called()

    def test_failed_trial_restores_prior_lab_save(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            profile = root / "profile"
            save = profile / "saves" / "data"
            save.parent.mkdir(parents=True)
            save.write_text("original")
            socket = root / "test.sock"

            def fail():
                self.assertFalse(save.exists())
                save.parent.mkdir()
                save.write_text("trial")
                raise RuntimeError("test failed")

            with (patch.multiple(lab, LAB=root, PROFILE=profile, SOCKET=socket),
                  patch.object(lab.subprocess, "Popen") as process,
                  patch.object(lab, "field_test", side_effect=fail),
                  patch.object(lab, "control", side_effect=lambda command: socket.unlink())):
                process.return_value.poll.return_value = None
                socket.touch()
                with self.assertRaisesRegex(RuntimeError, "test failed"):
                    lab.launch(True)
            self.assertEqual(save.read_text(), "original")
            self.assertEqual(next(root.glob("runs/*/trial/data")).read_text(), "trial")

    def test_reject_other_world(self):
        with tempfile.TemporaryDirectory() as tmp:
            src = Path(tmp) / "unknown.apworld"
            src.write_bytes(b"other version")
            with self.assertRaises(ValueError):
                accessible.patch(src, Path(tmp) / "copy")

    def test_both_ages_and_boss_required_after_balance(self):
        # Exercise the actual code inserted into the host world.
        reached = {"adult": True, "child": True}
        boss = {"Beat Test": True, "Victory": True}
        state = SimpleNamespace(sweep_for_advancements=lambda: None,
                                has=lambda name, player: boss[name])
        world = {"events": [{"name": "Beat Test"}, {"name": "Other"}]}
        doors = SimpleNamespace(DUNGEONS="shuffle",
                                DOORS={"test": {"kind": "into", "lands": reached}})
        namespace = dict(doors=doors, WORLD=world, VICTORY="Victory",
                         CollectionState=lambda multiworld: state, OptionError=ValueError)
        exec("class World:\n" + accessible.METHODS, namespace)
        test = namespace["World"]()
        test.setting_values = {"shuffle": "on"}
        test.player = 1

        def region(name, player):
            age = name.split("(")[1].rstrip(")")
            return SimpleNamespace(exits=[SimpleNamespace(can_reach=lambda s: reached[age])])

        test.multiworld = SimpleNamespace(get_region=region)
        test.pre_output()
        reached["child"] = False
        with self.assertRaises(ValueError):
            test.pre_output()
        reached["child"] = True
        boss["Beat Test"] = False
        with self.assertRaises(ValueError):
            test.pre_output()
        test.setting_values["shuffle"] = "off"
        test.pre_output()


if __name__ == "__main__":
    unittest.main()
