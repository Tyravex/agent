"""Exercise the actual flat SaveData adapter with non-following filesystem writes."""
import os
from pathlib import Path
import stat
import tempfile
import unittest
from unittest.mock import patch

namespace={}
root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('necesse.py').read_text(encoding='utf-8'),namespace)


class NecesseConfiguration(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);(self.root/'cfg').mkdir();self.target=self.root/'cfg/server.cfg'
    def configure(self,**changes):
        values=dict(TYRAVEX_GAME_HOST_PORT='32390',WORLD_NAME='Tyravex',MAX_PLAYERS='8',PAUSE_WHEN_EMPTY='true');values.update(changes)
        with patch.dict(os.environ,values):namespace['configure_necesse']({},self.root)
    def test_owner_settings_and_password_survive_while_allocation_is_corrected(self):
        self.target.write_bytes(b'SERVER = {\nport = 1,\nslots = 3,\npassword = owner-secret,\nmaxClientLatencySeconds = 45,\nMOTD = owner welcome // no trailing comma\n}\n')
        self.configure();raw=self.target.read_bytes()
        self.assertIn(b'port = 32390,',raw);self.assertIn(b'slots = 8,',raw)
        self.assertIn(b'password = owner-secret,',raw);self.assertIn(b'maxClientLatencySeconds = 45,',raw)
        self.assertIn(b'MOTD = owner welcome, // no trailing comma',raw)
        self.assertIn(b'pauseWhenEmpty = true,',raw);self.assertIn(b'zipSaves = true\n}',raw)
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        self.configure();self.assertEqual(raw,self.target.read_bytes())
        self.configure(PAUSE_WHEN_EMPTY='false');self.assertIn(b'pauseWhenEmpty = false,',self.target.read_bytes())
    def test_invalid_or_nested_data_is_rejected_without_replacement(self):
        for raw in [b'\xff',b'x'*131073,b'SERVER = {\nport = 1,\nPORT = 2\n}',b'SERVER = {\nfoo = {\nbar = 2\n}\n}',b'SERVER = {\nfoo = [1,2]\n}',b'SERVER = {\nfoo = "open\n}',b'SERVER = {\nport\r=1\n}',b'SERVER = {\nfoo = hi\xe2\x80\xa8there\n}',b'SERVER = {\nport = 1']:
            self.target.write_bytes(raw)
            with self.subTest(raw=raw[:60]),self.assertRaises((ValueError,UnicodeError,OSError)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)
    def test_path_like_worlds_and_unallocated_values_are_rejected(self):
        for values in [dict(WORLD_NAME='../world'),dict(WORLD_NAME=''),dict(WORLD_NAME='world.zip'),dict(MAX_PLAYERS='33'),dict(TYRAVEX_GAME_HOST_PORT='1'),dict(PAUSE_WHEN_EMPTY='yes')]:
            with self.assertRaises(ValueError):self.configure(**values)
            self.assertFalse(self.target.exists())
    def test_links_and_fifos_do_not_escape_or_block(self):
        outside=self.root/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
        with self.assertRaises((OSError,ValueError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((OSError,ValueError)):self.configure()


if __name__=='__main__':unittest.main()
