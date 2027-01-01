"""Exercise installation boundaries with original tiny fixtures, not a second fake implementation."""
from pathlib import Path
import hashlib,importlib.util,json,os,tempfile,unittest
from unittest import mock

SPEC=importlib.util.spec_from_file_location('installer','/test/install.py');MODULE=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(MODULE)

class ReHLDSInstallationTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.root=Path(self.temp.name);self.app=self.root/'app';self.app.mkdir();self.runtime=self.root/'runtime';self.base=self.runtime/'base';self.base.mkdir(parents=True);self.sdk=self.root/'sdk';self.sdk.mkdir()
        (self.sdk/'steamclient.so').write_bytes(b'Original SDK fixture');(self.sdk/'steamservice.so').symlink_to('/proc/1/root/private/never-follow')
        self.files={'hlds_linux':b'Original native fixture','engine_i486.so':b'Original engine fixture','cstrike/dlls/cs.so':b'Original GameDLL fixture','steam_appid.txt':b'10\n','cstrike/server.cfg':b'mp_timelimit 20\n'}
        for name,raw in self.files.items():
            path=self.base/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(raw)
        (self.runtime/'identity.json').write_text('{"fixture":73531}\n')
        (self.runtime/'files.json').write_text(json.dumps({name:dict(bytes=len(raw),sha256=hashlib.sha256(raw).hexdigest()) for name,raw in self.files.items()}))
        for name,value in [('ROOT',self.app),('PROJECT',self.app/'project'),('RECEIPT',self.app/'.tyravex-rehlds-install.json'),('RUNTIME',self.runtime),('SDK',self.sdk)]:
            patch=mock.patch.object(MODULE,name,value);patch.start();self.addCleanup(patch.stop)
        patch=mock.patch.dict(os.environ,TYRAVEX_DISK_MB='4096');patch.start();self.addCleanup(patch.stop)
    def test_fresh_install_skips_sdk_symlink_without_following_it(self):
        MODULE.install();self.assertEqual((self.app/'project/engine_i486.so').read_bytes(),self.files['engine_i486.so']);self.assertFalse((self.app/'.steam-home/.steam/sdk32/steamservice.so').exists());self.assertEqual(json.loads(MODULE.RECEIPT.read_bytes())['profile'],'rehlds')
    def test_reinstall_retains_owner_configuration_maps_and_addons(self):
        MODULE.install();project=self.app/'project';(project/'cstrike/server.cfg').write_text('hostname "Owner fixture"\n');(project/'cstrike/maps/owner.bsp').parent.mkdir(parents=True);(project/'cstrike/maps/owner.bsp').write_bytes(b'Original map fixture 73531');(project/'addons').mkdir();(project/'addons/owner.txt').write_text('Original addon fixture')
        MODULE.install();self.assertEqual((project/'cstrike/server.cfg').read_text(),'hostname "Owner fixture"\n');self.assertEqual((project/'cstrike/maps/owner.bsp').read_bytes(),b'Original map fixture 73531');self.assertEqual((project/'addons/owner.txt').read_text(),'Original addon fixture')
    def test_foreign_installation_is_not_converted(self):
        MODULE.PROJECT.mkdir();(MODULE.PROJECT/'owner.txt').write_text('Vanilla owner')
        with self.assertRaisesRegex(ValueError,'REHLDS_FRESH_INSTALL_REQUIRED'):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Vanilla owner')
    def test_project_symlink_is_rejected(self):
        MODULE.PROJECT.symlink_to(self.base,target_is_directory=True)
        with self.assertRaises(ValueError):MODULE.install()
    def test_receipt_symlink_is_rejected(self):
        MODULE.RECEIPT.symlink_to(self.runtime/'identity.json')
        with self.assertRaises(ValueError):MODULE.install()
    def test_owner_symlink_is_rejected_before_copy(self):
        MODULE.install();(MODULE.PROJECT/'owner-link').symlink_to(self.runtime/'identity.json')
        with self.assertRaises(AssertionError):MODULE.install()
    def test_fifo_is_rejected_without_blocking(self):
        MODULE.install();os.mkfifo(MODULE.PROJECT/'owner-fifo')
        with self.assertRaises(AssertionError):MODULE.install()
    def test_modified_pinned_source_cannot_install(self):
        (self.base/'engine_i486.so').write_bytes(b'Wrong engine')
        with self.assertRaises(AssertionError):MODULE.install()
        self.assertEqual(list(MODULE.PROJECT.iterdir()),[]);self.assertFalse(MODULE.RECEIPT.exists())
    def test_missing_disk_budget_is_rejected(self):
        with mock.patch.dict(os.environ,{},clear=True):
            with self.assertRaises(KeyError):MODULE.install()
    def test_below_minimum_budget_is_rejected(self):
        with mock.patch.dict(os.environ,TYRAVEX_DISK_MB='1'):
            with self.assertRaises(AssertionError):MODULE.install()
    def test_full_disk_is_rejected_without_replacing_owner_files(self):
        MODULE.install();(MODULE.PROJECT/'owner.txt').write_text('Original owner data')
        with mock.patch.object(MODULE.shutil,'disk_usage',return_value=type('Disk',(),{'free':0})()):
            with self.assertRaisesRegex(ValueError,'REHLDS_DISK_LIMIT'):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Original owner data')
    def test_receipt_failure_restores_previous_project(self):
        MODULE.install();(MODULE.PROJECT/'owner.txt').write_text('Original transaction data');before=MODULE.RECEIPT.read_bytes()
        with mock.patch.object(MODULE.os,'replace',side_effect=OSError('Original fixture write failure')):
            with self.assertRaises(OSError):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Original transaction data');self.assertEqual(MODULE.RECEIPT.read_bytes(),before)

if __name__=='__main__':unittest.main(verbosity=2)
