"""Tests for the lab controls and generation checks. No GPU or game files needed."""

import json
from pathlib import Path
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch
import zipfile

import lab
import lab_setup
from lab_setup import accessible


class LabTests(unittest.TestCase):
    def test_souls_full(self):
        import yaml

        template, _ = lab_setup.player_template("souls-full", "six_medallions")
        player = yaml.safe_load(template)
        settings = player[player["game"]]
        self.assertEqual(settings["shuffle_boss_entrances"], "on")
        self.assertTrue(settings["shuffle_grotto_entrances"])
        self.assertTrue(settings["shuffle_boss_souls"])
        self.assertTrue(settings["mixed_entrance_pools"])
        self.assertTrue(settings["shuffle_interior_entrances"])
        self.assertEqual(settings["bridge_goal"], "6 of bosses")
        self.assertFalse(settings.get("decoupled_entrances"))
        self.assertFalse(settings.get("shuffle_overworld_entrances"))

    def test_dungeon_chain_and_detached_cycle(self):
        bosses = {"first>boss-a", "second>boss-b"}
        pins = {"field>grotto": "forest>first", "first>boss-a": "desert>second@main",
                "second>boss-b": "town>shop", "town>shop": "first>boss-a",
                "forest>first": "second>boss-b", "desert>second@main": "field>grotto"}
        self.assertEqual(sorted(lab_setup.chain_lengths(pins, set(pins), bosses)), [0, 0, 0, 2])
        pins["field>grotto"], pins["second>boss-b"] = pins["second>boss-b"], pins["field>grotto"]
        with self.assertRaisesRegex(ValueError, "no outside entrance"):
            lab_setup.chain_lengths(pins, set(pins), bosses)

    def test_mixed_presets(self):
        import yaml

        for preset in ("souls", "hunt"):
            template, _ = lab_setup.player_template(preset, "six_medallions")
            player = yaml.safe_load(template)
            settings = player[player["game"]]
            for key in ("mixed_entrance_pools", "shuffle_interior_entrances", "shuffle_warp_songs",
                        "shuffle_owl_drops", "king_zora_moved", "dampes_diary"):
                self.assertTrue(settings[key])
            for key in ("shuffle_grotto_entrances", "shuffle_overworld_entrances", "shuffle_spawns",
                        "shuffle_boss_entrances", "decoupled_entrances"):
                self.assertFalse(settings.get(key))
            if preset == "souls":
                self.assertTrue(settings["shuffle_boss_souls"])
                self.assertEqual(settings["bridge_goal"], "6 of bosses")
                self.assertEqual(settings["ganons_boss_key_goal"], "6 of rewards")
            else:
                self.assertEqual(settings["win_condition"], "triforce_hunt")
                self.assertFalse(settings.get("shuffle_boss_souls"))

    def test_mixed_choices_respect_direction_and_age(self):
        doors = {}
        for name, kind, ages in (("shop", "interior-into", ["child"]),
                                 ("house", "interior-into", ["adult", "child"]),
                                 ("temple", "into", ["adult"]),
                                 ("hole", "grotto-into", ["child", "adult"]),
                                 ("boss", "boss-into", ["child", "adult"])):
            edges = {age: [{"rule": True}] for age in ages}
            doors[name] = dict(kind=kind, pair=name+"-exit", leaves=edges, lands=edges, ganon=False)
            doors[name+"-exit"] = dict(kind="out", pair=name, leaves=edges, lands=edges)
        choices = accessible.mixed_choices(doors)
        self.assertEqual(choices["shop"], ["house"])
        self.assertEqual(choices["temple-exit"], ["house-exit"])
        self.assertIn("temple", choices["house"])
        self.assertIn("house", choices["temple"])
        full = accessible.mixed_choices(doors, full=True)
        self.assertIn("boss", full["hole"])
        self.assertIn("hole-exit", full["boss-exit"])
        self.assertIn("temple", full["boss"])
        self.assertNotIn("boss-exit", full["shop"])

    def test_shuffled_warps_require_distinct_areas(self):
        song = {"child": "a", "adult": "b"}
        world = {"warps": [{"warps": {"song": {}}, "landings": [song]},
                           {"warps": {"owl": {}}, "landings": [{"child": "c"}]}],
                 "spawns": {"starts": [{"spawn": x, "age": "child", "area": x} for x in ("a", "c")]}}
        rolls = {"warps": {"songs": {"song": song}, "owls": {"owl": "c"}}}
        lab_setup.check_shuffled_warps(world, rolls)
        world["spawns"]["starts"][1]["area"] = "a"
        with self.assertRaises(ValueError):
            lab_setup.check_shuffled_warps(world, rolls)

    def test_market_forward_and_return(self):
        fronts = [*accessible.MARKET, "fixed"]
        namespace = {"DOORS": {"out-" + f: {"pair": f} for f in fronts}}
        exec("class Pool:\n    def choices(self, kind, door, same):\n"
             + accessible.LIMIT_MARKET + "\n        return same", namespace)
        choices = namespace["Pool"]().choices
        for kind, prefix in (("interior-into", ""), ("interior-out", "out-")):
            doors = [prefix + f for f in fronts]
            for door in doors[:-1]:
                self.assertEqual(choices(kind, door, doors), [t for t in doors[:-1] if t != door])
            self.assertEqual(choices(kind, doors[-1], doors), [doors[-1]])
        self.assertEqual(choices("into", "a", ["a", "b"]), ["a", "b"])

    def test_escape_requires_matching_dungeon(self):
        with tempfile.TemporaryDirectory() as tmp, patch.object(lab, "LAB", Path(tmp)), patch.object(lab, "enter") as enter:
            with zipfile.ZipFile(Path(tmp) / "slot.apznx", "w") as slot:
                slot.writestr("seed.json", json.dumps({"rolls": {"doors": []}}))
            with self.assertRaisesRegex(RuntimeError, "Sacred Forest Meadow"):
                lab.escape_test()
            enter.assert_not_called()

    def test_market_settings(self):
        import yaml

        template, _ = lab_setup.player_template("market", "six_medallions")
        player = yaml.safe_load(template)
        settings = player[player["game"]]
        self.assertTrue(settings["shuffle_interior_entrances"])
        self.assertTrue(settings["king_zora_moved"])
        self.assertFalse(settings.get("shuffle_boss_entrances"))
        self.assertFalse(settings.get("shuffle_grotto_entrances"))
        self.assertEqual(settings["entrance_hints"], 10)
        self.assertEqual(settings["shop_slots"], 2)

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
            self.assertTrue(o["skip_cutscenes"])
            self.assertEqual((o["keys"], o["key_rings"], o["boss_keys"]), ("anywhere", "on", "anywhere"))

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
                  patch.object(lab, "control", side_effect=lambda command: socket.unlink())):
                process.return_value.poll.return_value = None
                socket.touch()
                with self.assertRaisesRegex(RuntimeError, "test failed"):
                    lab.launch(fail)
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
        test.verify_routes()
        reached["child"] = False
        with self.assertRaises(ValueError):
            test.verify_routes()
        reached["child"] = True
        boss["Beat Test"] = False
        with self.assertRaises(ValueError):
            test.verify_routes()
        test.setting_values["shuffle"] = "off"
        test.verify_routes()


if __name__ == "__main__":
    unittest.main()
