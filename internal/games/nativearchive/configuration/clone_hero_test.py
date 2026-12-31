"""Verify private lobby settings, disabled auxiliary sockets and non-following files."""
import configparser
import os
from pathlib import Path
import stat
import tempfile
import unittest

namespace={}
module=Path(__file__).resolve().parents[2]
exec((module/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('clone-hero.py').read_text(encoding='utf-8'),namespace)

class CloneHeroConfiguration(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.base=Path(temporary.name)/'project';self.base.mkdir()
        self.target=self.base/'settings.ini'
        self.values=dict(SERVER_NAME='Tyravex Clone Hero',MAX_PLAYERS='4',MAX_SPECTATORS='4')
    def configure(self):
        namespace['configure_clone_hero'](self.base,self.base,self.values,'32490')
    def test_owner_rules_survive_and_auxiliary_sockets_are_disabled(self):
        self.target.write_text('[online]\nmaxplayers=99\nmaxspectators=99\nlowsongspeed=75\n[redis]\nredis_enable=1\n[udpevents]\nudp_events_enable=1\n')
        self.configure();config=configparser.RawConfigParser();config.read(self.target)
        self.assertEqual(config.get('online','maxplayers'),'4')
        self.assertEqual(config.get('online','maxspectators'),'4')
        self.assertEqual(config.get('online','lowsongspeed'),'75')
        self.assertEqual(config.get('redis','redis_enable'),'0')
        self.assertEqual(config.get('udpevents','udp_events_enable'),'0')
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        initial=self.target.read_bytes();self.configure();self.assertEqual(initial,self.target.read_bytes())
        bundle=self.base.parent/'.native-clone-hero/bundle'
        self.assertEqual(os.environ['DOTNET_BUNDLE_EXTRACT_BASE_DIR'],str(bundle))
        self.assertEqual(stat.S_IMODE(bundle.stat().st_mode),0o700)
    def test_ambiguous_malformed_or_oversized_settings_are_not_replaced(self):
        for raw in [b'[online]\nx=1\nx=2',b'[online]\n[ONLINE]\nx=2',b'no section',b'\xff',b'x'*131073]:
            self.target.write_bytes(raw)
            with self.assertRaises((ValueError,UnicodeError,OSError,configparser.Error)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)
    def test_links_and_fifos_cannot_escape_or_block(self):
        outside=self.base.parent/'outside';outside.write_bytes(b'owner data');self.target.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner data');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.target.unlink();directory=self.base.parent/'.native-clone-hero';directory.mkdir();(directory/'bundle').symlink_to(self.base,target_is_directory=True)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertFalse((self.base/'.tyravex').exists())
    def test_empty_or_control_character_names_are_rejected(self):
        for name in [' ','bad\x1bname','bad\u2028name','bad\x7fname']:
            self.values['SERVER_NAME']=name
            with self.assertRaises(ValueError):self.configure()

if __name__=='__main__':unittest.main()
