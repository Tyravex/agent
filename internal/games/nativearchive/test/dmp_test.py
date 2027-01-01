import json
import os
from pathlib import Path
import tempfile
import unittest

if "configure_dmp" not in globals():
    from nativearchive.configuration import dmp as implementation
    from nativeruntime.bounded_file import _managed_file
    implementation._managed_file = _managed_file
    configure_dmp, dmp_world = implementation.configure_dmp, implementation.dmp_world

class DMPBoundaries(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.root=Path(self.tmp.name);self.base=self.root/'project';self.base.mkdir();(self.base/'Universe').mkdir();(self.base/'Universe/subspace.txt').write_text('7\n639344142508998774\n73531\n1\n');(self.base/'Config').mkdir();(self.base/'Config/Settings.txt').write_text('cheats=False\nport=1\nhttpPort=8080\naddress=127.0.0.1\nmodpackMode=GAMEDATA\n')
        self.values=dict(SERVER_NAME='Tyravex fixture',MAX_PLAYERS='8',GAME_MODE='SANDBOX',WARP_MODE='SUBSPACE',DIFFICULTY='NORMAL',WHITELIST_ENABLED='false')
    def tearDown(self):self.tmp.cleanup()
    def run_config(self):configure_dmp(self.base,self.values,'33120')
    def assert_recovery(self):
        before=(self.base/'Config/Settings.txt').read_bytes()
        with self.assertRaises((ValueError,OSError)):self.run_config()
        self.assertEqual((self.base/'Config/Settings.txt').read_bytes(),before)
    def test_native_snapshot_enforces_ports_and_preserves_owner_options(self):
        self.run_config();raw=(self.root/'.native-dmp/Settings.txt').read_text();self.assertIn('cheats=False\n',raw);self.assertIn('port=33120\n',raw);self.assertIn('httpPort=0\n',raw);self.assertIn('modpackMode=NONE\n',raw)
        public=self.base/'Config/Settings.txt';public.write_text(public.read_text().replace('port=33120','port=1234'))
        self.assertIn('port=33120\n',(self.root/'.native-dmp/Settings.txt').read_text());self.run_config();self.assertIn('port=33120\n',public.read_text())
    def test_world_identity_preserved(self):
        before=(self.base/'Universe/subspace.txt').read_bytes();self.run_config();self.assertEqual(dmp_world(self.base)['id'],7);self.assertEqual((self.base/'Universe/subspace.txt').read_bytes(),before)
    def test_all_game_modes_share_runtime(self):
        for mode in ['SANDBOX','SCIENCE','CAREER']:
            self.values['GAME_MODE']=mode;self.run_config();self.assertIn('gameMode='+mode+'\n',(self.root/'.native-dmp/Settings.txt').read_text())
    def test_missing_world_never_recreates(self):(self.base/'Universe/subspace.txt').unlink();self.assert_recovery();self.assertFalse((self.base/'Universe/subspace.txt').exists())
    def test_invalid_worlds(self):
        for raw in [b'',b'0\n1\nNaN\n1\n',b'0\n1\n1\ninf\n',b'-1\n1\n1\n1\n',b'0\n0\n1\n1\n',b'0\n1\n1\n1\nextra',b'\xff',b'x'*4097]:
            (self.base/'Universe/subspace.txt').write_bytes(raw);self.assert_recovery()
    def test_linked_world(self):
        p=self.base/'Universe/subspace.txt';p.unlink();p.symlink_to(self.base/'Config/Settings.txt');self.assert_recovery()
    def test_hardlinked_world(self):
        p=self.base/'Universe/subspace.txt';os.link(p,self.root/'other');self.assert_recovery()
    def test_fifo_world(self):
        p=self.base/'Universe/subspace.txt';p.unlink();os.mkfifo(p);self.assert_recovery()
    def test_sparse_world(self):
        with (self.base/'Universe/subspace.txt').open('wb') as stream:stream.truncate(1024**3)
        self.assert_recovery()
    def test_linked_world_parent(self):
        p=self.base/'Universe';p.rename(self.root/'old');p.symlink_to(self.root/'old',target_is_directory=True);self.assert_recovery()
    def test_linked_public_config(self):
        p=self.base/'Config';p.rename(self.root/'old');p.symlink_to(self.root/'old',target_is_directory=True)
        with self.assertRaises(OSError):self.run_config()
    def test_linked_private_config(self):
        (self.root/'foreign').mkdir();(self.root/'.native-dmp').symlink_to(self.root/'foreign',target_is_directory=True)
        with self.assertRaises(OSError):self.run_config()
        self.assertEqual(list((self.root/'foreign').iterdir()),[])
    def test_duplicate_keys_rejected(self):
        (self.base/'Config/Settings.txt').write_text('port=1\nport=2\n')
        with self.assertRaises(ValueError):self.run_config()
        self.assertFalse((self.root/'.native-dmp').exists())
    def test_oversized_config(self):
        (self.base/'Config/Settings.txt').write_bytes(b'x'*131073)
        with self.assertRaises(ValueError):self.run_config()
    def test_invalid_server_name(self):
        self.values['SERVER_NAME']='a\nport=1'
        with self.assertRaises(ValueError):self.run_config()
    def test_gameplay_and_modcontrol_remain_in_project_backups(self):
        (self.base/'Config/GameplaySettings.txt').write_text('funds=73531\n');(self.base/'Config/mod-control.txt').write_text('# original test data\n');self.run_config()
        self.assertEqual((self.base/'Config/GameplaySettings.txt').read_text(),'funds=73531\n')

if __name__ == '__main__':
    suite=unittest.defaultTestLoader.loadTestsFromTestCase(DMPBoundaries)
    result=unittest.TextTestRunner(verbosity=2).run(suite)
    if not result.wasSuccessful():raise SystemExit(1)
    print('DMP_CONFIGURATION_BOUNDARY_PASS checks='+str(result.testsRun),flush=True)
