"""Exercise native configuration boundaries without downloading a game or using credentials."""
import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

root = Path(__file__).resolve().parents[2]
scope = {"__name__": "nwn_boundary"}
for path in [root / "nativeruntime/bounded_file.py", root / "nativearchive/configuration/neverwinter-nights-ee.py",
             root / "nativeruntime/stdin_supervisor.py", root / "nativearchive/nwn_supervisor.py"]:
    exec(compile(path.read_bytes(), str(path), "exec"), scope)
recipe = json.loads((root / "nativearchive/recipes/neverwinter-nights-ee.json").read_bytes())


class NWNBoundaries(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(); self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.values = {field["name"]: field["default"] for field in recipe["variables"]}
        self.values["MODULE_NAME"] = "tyravex_test"
        self.module = self.base / "user/modules/tyravex_test.mod"
        self.module.parent.mkdir(parents=True); self.module.write_bytes(b"MOD V1.0" + b"x" * 160)
        self.saved_home = os.environ.get("HOME")
        self.addCleanup(self.restore_home)

    def restore_home(self):
        if self.saved_home is None:os.environ.pop("HOME", None)
        else:os.environ["HOME"] = self.saved_home

    def configure(self):return scope["configure_nwn"](self.base, self.values, "32920")

    def test_missing_module_never_starts_a_new_world(self):
        self.module.unlink()
        with self.assertRaisesRegex(ValueError, "NATIVE_NWN_MODULE_REQUIRED"):self.configure()

    def test_module_stem_and_console_injection_rejected(self):
        for field, value in [("MODULE_NAME", "../world"), ("MODULE_NAME", "a.mod"),
                             ("SERVER_NAME", "test\x85name"), ("JOIN_PASSWORD", "password\nquit"),
                             ("DM_PASSWORD", "short"), ("MAX_PLAYERS", "65"), ("ADVERTISE_ONLINE", "yes")]:
            with self.subTest(field=field):
                previous = self.values[field]; self.values[field] = value
                with self.assertRaises(ValueError):self.configure()
                self.values[field] = previous

    def test_assigned_port_and_private_aliases_override_owner_paths(self):
        p = self.base / "user/nwn.ini"; p.write_text("[Alias]\nHD0=/outside\n[Owner]\nkeep=yes\n")
        args = self.configure()
        self.assertEqual(args[args.index("-port") + 1], "32920")
        self.assertNotIn("/outside", p.read_text()); self.assertIn("keep=yes", p.read_text())
        self.assertEqual(p.stat().st_mode & 0o777, 0o600)

    def test_symlink_module_is_rejected(self):
        self.module.unlink(); self.module.symlink_to("/etc/hosts")
        with self.assertRaises(OSError):self.configure()

    def test_symlink_user_directory_is_rejected(self):
        self.module.unlink(); self.module.parent.rmdir(); (self.base / "user").rmdir()
        (self.base / "user").symlink_to(self.base, target_is_directory=True)
        with self.assertRaises(OSError):self.configure()

    def test_identity_is_preserved_and_private(self):
        p = self.base / "user/cryptographic_secret"; p.write_bytes(b"opaque-owner-identity")
        self.configure(); self.assertEqual(p.read_bytes(), b"opaque-owner-identity")
        self.assertEqual(p.stat().st_mode & 0o777, 0o600)

    def test_unmanaged_reserved_slot_is_never_overwritten(self):
        p = self.base / "user/saves/000002 - owner"; p.mkdir(parents=True)
        with self.assertRaisesRegex(ValueError, "SLOT_IN_USE"):self.configure()
        self.assertTrue(p.is_dir())

    def test_save_without_receipt_requires_recovery(self):
        p = self.base / "user/saves/000002 - tyravex/tyravex_test.sav"
        p.parent.mkdir(parents=True); p.write_bytes(b"MOD V1.0" + b"x" * 160)
        with self.assertRaisesRegex(ValueError, "REQUIRES_RECOVERY"):self.configure()

    def test_saved_checkpoint_cannot_change_module(self):
        self.configure(); self.values["MODULE_NAME"] = "another"
        with self.assertRaisesRegex(ValueError, "CHECKPOINT_MISMATCH"):self.configure()

    def test_valid_checkpoint_reloads_without_original_module(self):
        self.configure(); self.module.unlink()
        saved = self.base / "user/saves/000002 - tyravex/tyravex_test.sav"
        saved.parent.mkdir(); saved.write_bytes(b"MOD V1.0" + b"x" * 160)
        marker = self.base / ".native-nwn/checkpoint.json"
        marker.write_text(json.dumps({"schemaVersion": 1, "module": "tyravex_test", "saved": True}))
        args = self.configure(); self.assertIn("-load", args); self.assertNotIn("-module", args)

    def test_fake_native_acknowledged_save_and_quit(self):
        self.configure()
        code = '''import os,pathlib,sys
assert os.isatty(0) and os.isatty(1)
for line in sys.stdin:
 with open('received-native-input.txt','a') as log:log.write(line)
 if line.strip()=='forcesave 2 tyravex':
  p=pathlib.Path('user/saves/000002 - tyravex/tyravex_test.sav');p.parent.mkdir(exist_ok=True);p.write_bytes(b'MOD V1.0'+b'x'*160)
  print('Server: Save complete',flush=True)
 elif line.strip()=='quit':break
'''
        previous = Path.cwd()
        try:
            os.chdir(self.base)
            result = scope["supervise_nwn"](sys.executable, ["-u", "-c", code], self.base,
                                               self.values, io.BytesIO(b"forcesave,2,owner\n,forcesave,2,owner\nplayerpassword,newsecret\nport,9999\nquit\n"), save_timeout=3)
        finally:os.chdir(previous)
        self.assertEqual(result, 0)
        self.assertEqual((self.base / "received-native-input.txt").read_text().splitlines(), ["forcesave 2 tyravex", "quit"])
        self.assertTrue(json.loads((self.base / ".native-nwn/checkpoint.json").read_bytes())["saved"])


    def test_fifo_config_fails_without_blocking(self):
        os.mkfifo(self.base / "user/nwn.ini")
        with self.assertRaises((ValueError, OSError)):self.configure()

    def test_invalid_native_toml_is_not_silently_replaced(self):
        p = self.base / "user/settings.tml"; p.write_text("key = [invalid")
        with self.assertRaises(ValueError):self.configure()
        self.assertEqual(p.read_text(), "key = [invalid")

    def test_acknowledgement_without_a_fresh_save_does_not_quit(self):
        self.configure()
        code = "import sys,time; line=sys.stdin.readline(); print('Server: Save complete',flush=True); time.sleep(.5)"
        previous = Path.cwd()
        try:
            os.chdir(self.base)
            result = scope["supervise_nwn"](sys.executable, ["-u", "-c", code], self.base,
                                               self.values, io.BytesIO(b"quit\n"), save_timeout=.1)
        finally:os.chdir(previous)
        self.assertEqual(result, 0)
        self.assertFalse(json.loads((self.base / ".native-nwn/checkpoint.json").read_bytes())["saved"])


if __name__ == "__main__":unittest.main()
