import os, stat, tempfile, unittest
from pathlib import Path

class SoldatBoundaries(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.root=Path(self.tmp.name)
        self.project=self.root/'project';self.project.mkdir()
        self.values=dict(SERVER_NAME='Tyravex Soldat',MAX_PLAYERS='8',GAME_MODE='3',LAN_ONLY='true',ADMIN_PASSWORD='isolated-admin-password',JOIN_PASSWORD='')
        self.path=self.project/'soldat.ini'
    def tearDown(self):self.tmp.cleanup()
    def configure(self):configure_soldat(self.project,self.project,self.values,'33340')
    def read(self):
        c=configparser.ConfigParser(interpolation=None);c.read(self.path);return c
    def test_owner_settings_and_case_alias_port_are_preserved_or_enforced(self):
        self.path.write_text('[GAME]\nGameStyle=0\nFriendly_Fire=1\n[NETWORK]\nport=1\nPORT=2\nServer_Name=owner\nAdmin_Password=old\nGreeting_Message=owner message\n')
        self.configure();c=self.read()
        self.assertEqual(c['NETWORK']['Port'],'33340');self.assertEqual(c['NETWORK']['Greeting_Message'],'owner message')
        self.assertEqual(c['NETWORK']['Lobby_Register'],'0');self.assertEqual(c['NETWORK']['ASE_Register'],'0')
        self.assertEqual(c['GAME']['Friendly_Fire'],'1');self.assertEqual(c['GAME']['GameStyle'],'3')
        self.assertEqual(stat.S_IMODE(self.path.stat().st_mode),0o600)
        self.values.update(GAME_MODE='6',LAN_ONLY='false');self.configure();c=self.read()
        self.assertEqual(c['GAME']['GameStyle'],'6');self.assertEqual(c['NETWORK']['Lobby_Register'],'1')
    def test_missing_directories_are_created_privately(self):
        self.configure()
        for item in ['logs/.tyravex','logs/kills/.tyravex','anti-cheat/.tyravex']:
            self.assertTrue((self.project/item).is_file())
    def test_symlink_config_is_rejected_without_overwriting_target(self):
        outside=self.root/'outside';outside.write_bytes(b'owner')
        self.path.symlink_to(outside)
        with self.assertRaises(OSError):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner')
    def test_fifo_config_is_rejected_without_blocking(self):
        os.mkfifo(self.path)
        with self.assertRaises(ValueError):self.configure()
    def test_oversized_and_invalid_utf8_ini_remain_unchanged(self):
        for value in [b'x'*131073,b'\xff',b'[NETWORK]\nPort=1\nPort=2\n']:
            self.path.write_bytes(value)
            with self.assertRaises((ValueError,UnicodeError,configparser.Error)):self.configure()
            self.assertEqual(self.path.read_bytes(),value)
    def test_linked_runtime_directory_is_rejected(self):
        outside=self.root/'outside';outside.mkdir();(self.project/'logs').symlink_to(outside,target_is_directory=True)
        with self.assertRaises(OSError):self.configure()
        self.assertEqual(list(outside.iterdir()),[])
    def test_names_and_passwords_cannot_inject_ini(self):
        for key,value in [('SERVER_NAME','name\n[NETWORK]'),('SERVER_NAME','name;quit'),('ADMIN_PASSWORD','short'),('JOIN_PASSWORD','pass\nPort=1')]:
            values=self.values.copy();values[key]=value
            with self.assertRaises(ValueError):configure_soldat(self.project,self.project,values,'33340')
        self.assertFalse(self.path.exists())

unittest.main()
