"""Real no-follow/atomic file checks; these tests require Linux, not a path mock."""
from pathlib import Path
import os
import stat
import sys
import tempfile
import unittest

if sys.platform.startswith("linux"):
    sys.path.insert(0, "/boundary-helper")
    from bounded_file import _managed_file
from configuration import transform_server_config


@unittest.skipUnless(sys.platform.startswith("linux"), "Requires real Linux no-follow descriptors")
class LinuxBoundaries(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="stk-boundary-")
        self.base = Path(self.temporary.name) / "project"
        self.base.mkdir()
        self.values = {"SERVER_NAME": "Tyravex Test", "MAX_PLAYERS": "8", "GAME_MODE": "3", "DIFFICULTY": "1", "JOIN_PASSWORD": ""}

    def tearDown(self):
        self.temporary.cleanup()

    def configure(self):
        return _managed_file(self.base, [], "server_config.xml", lambda old: transform_server_config(old, self.values, "30100"))

    def test_first_boot_writes_private_regular_file(self):
        self.configure()
        target = self.base / "server_config.xml"
        metadata = target.lstat()
        self.assertTrue(stat.S_ISREG(metadata.st_mode))
        self.assertEqual(stat.S_IMODE(metadata.st_mode), 0o600)

    def test_config_symlink_does_not_change_the_target(self):
        external = self.base.parent / "outside.xml"
        external.write_bytes(b"outside-owner-data")
        (self.base / "server_config.xml").symlink_to(external)
        with self.assertRaises(OSError):
            self.configure()
        self.assertEqual(external.read_bytes(), b"outside-owner-data")
        self.assertTrue((self.base / "server_config.xml").is_symlink())

    def test_linked_project_directory_is_rejected(self):
        external = self.base.parent / "outside"
        external.mkdir()
        link = self.base.parent / "project-link"
        link.symlink_to(external, target_is_directory=True)
        with self.assertRaises(OSError):
            _managed_file(link, [], "server_config.xml", lambda _old: b"modified")
        self.assertEqual(list(external.iterdir()), [])

    def test_linked_private_state_directory_is_rejected(self):
        external = self.base.parent / "outside"
        external.mkdir()
        (self.base / "state").symlink_to(external, target_is_directory=True)
        with self.assertRaises(OSError):
            _managed_file(self.base, ["state"], "config.xml", lambda _old: b"modified")
        self.assertEqual(list(external.iterdir()), [])

    def test_fifo_is_rejected_without_blocking(self):
        target = self.base / "server_config.xml"
        os.mkfifo(target)
        with self.assertRaises(ValueError):
            self.configure()
        self.assertTrue(stat.S_ISFIFO(target.lstat().st_mode))

    def test_invalid_owner_xml_preserves_file_and_unrelated_data(self):
        target = self.base / "server_config.xml"
        original = b'<server-config version="6"><server-port value="1"/><server-port value="2"/></server-config>'
        target.write_bytes(original)
        (self.base / "owner.txt").write_bytes(b"keep")
        with self.assertRaises(ValueError):
            self.configure()
        self.assertEqual(target.read_bytes(), original)
        self.assertEqual((self.base / "owner.txt").read_bytes(), b"keep")
        self.assertEqual(sorted(p.name for p in self.base.iterdir()), ["owner.txt", "server_config.xml"])

    def test_atomic_replacement_keeps_old_open_descriptor_unchanged(self):
        target = self.base / "server_config.xml"
        original = b'<server-config version="6"><motd value="owner"/></server-config>'
        target.write_bytes(original)
        with target.open("rb") as previous:
            self.configure()
            self.assertEqual(previous.read(), original)
        self.assertIn(b'server-port value="30100"', target.read_bytes())
        self.assertIn(b'motd value="owner"', target.read_bytes())


if __name__ == "__main__":
    unittest.main(verbosity=2)
