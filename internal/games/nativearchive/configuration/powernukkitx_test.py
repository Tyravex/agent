"""Exercise the distro YAML boundary without a network or server download."""
import os
from pathlib import Path
import stat
import tempfile
import unittest
import yaml
namespace={};module=Path(__file__).resolve().parents[2]
exec((module/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('powernukkitx.py').read_text(encoding='utf-8'),namespace)

class PowerNukkitXConfiguration(unittest.TestCase):
    def setUp(self):
        tmp=tempfile.TemporaryDirectory();self.addCleanup(tmp.cleanup)
        self.base=Path(tmp.name)/'project';self.base.mkdir();self.target=self.base/'pnx.yml'
        self.values=dict(SERVER_NAME='Tyravex PNX',MAX_PLAYERS='20',ACCEPT_LICENSE='true')
        old=os.umask(0o022);self.addCleanup(lambda:os.umask(old))
    def configure(self):namespace['configure_powernukkitx'](self.base,self.base,self.values,'32494')
    def test_owner_yaml_survives_and_allocation_is_authoritative(self):
        self.target.write_text('settings:\n  port: 1\n  defaultLevelName: owner-world\n  xboxAuth: false\nnetwork-settings:\n  enableQuery: true\n  nethernet:\n    signalingMode: nxs\n    udpPort: 0\ngameplay-settings:\n  difficulty: 3\nowner-list: [first, second]\n')
        self.configure();data=yaml.safe_load(self.target.read_bytes())
        self.assertEqual(data['settings']['port'],32494);self.assertEqual(data['settings']['defaultLevelName'],'owner-world')
        self.assertTrue(data['settings']['xboxAuth']);self.assertFalse(data['misc-settings']['enableMetrics'])
        self.assertEqual(data['gameplay-settings']['difficulty'],3);self.assertEqual(data['owner-list'],['first','second'])
        net=data['network-settings'];self.assertFalse(net['enableQuery']);self.assertEqual(net['nethernet']['signalingPort'],32494);self.assertEqual(net['nethernet']['udpPort'],32494);self.assertEqual(net['nethernet']['stun-servers'],[])
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        before=self.target.read_bytes();self.configure();self.assertEqual(self.target.read_bytes(),before)
        self.assertEqual(stat.S_IMODE((self.base.parent/'.native-powernukkitx/tmp').stat().st_mode),0o700)
    def test_yaml_ambiguity_bombs_and_arbitrary_constructors_are_rejected(self):
        cases=[b'[]',b'null',b'settings: 1',b'settings: {}\nSETTINGS: {}',b'settings:\n  port: 1\n  port: 2',b'x: &a [1]\ny: *a',b'x: !!python/object/apply:os.system [id]',b'x: !!str a',b'x: .nan',b'x: 2020-01-01',b'---\nx: 1\n---\nx: 2',b'x: '+b'['*20+b'1'+b']'*20,b'\xff',b'x'*131073]
        for raw in cases:
            self.target.write_bytes(raw)
            with self.assertRaises((ValueError,UnicodeError,OSError,yaml.YAMLError)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)
    def test_nonfollowing_configuration_and_native_temp_paths(self):
        outside=self.base.parent/'outside';outside.write_bytes(b'owner data');self.target.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner data');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.target.unlink();folder=self.base.parent/'.native-powernukkitx';folder.mkdir();(folder/'tmp').symlink_to(self.base,target_is_directory=True)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertFalse((self.base/'.tyravex').exists())
    def test_identity_is_preserved_and_special_paths_rejected(self):
        keys=self.base/'keys';keys.mkdir();key=keys/'identity.pem';key.write_bytes(b'isolated-test-key-marker');self.configure()
        self.assertEqual(key.read_bytes(),b'isolated-test-key-marker');self.assertEqual(stat.S_IMODE(key.stat().st_mode),0o600)
        key.unlink();outside=self.base.parent/'outside';outside.write_bytes(b'owner-data');key.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner-data');key.unlink();os.mkfifo(key)
        with self.assertRaises((ValueError,OSError)):self.configure()
    def test_license_is_never_accepted_by_default_or_invalid_name(self):
        for value in ['false','','yes']:
            self.values['ACCEPT_LICENSE']=value
            with self.assertRaises(ValueError):self.configure()
            self.assertFalse(self.target.exists())
        self.values['ACCEPT_LICENSE']='true'
        for value in [' ','bad\u2028name','bad\x1bname']:
            self.values['SERVER_NAME']=value
            with self.assertRaises(ValueError):self.configure()
