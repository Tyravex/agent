"""Exercise the actual installer and source-path validator with original tiny Linux fixtures."""
from pathlib import Path
import hashlib,importlib.util,json,os,tempfile,unittest
from unittest import mock

def load(name,path):
    spec=importlib.util.spec_from_file_location(name,path);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module);return module
MODULE=load('installer','/test/install.py');SOURCE=load('source','/test/source.py')

class InstallationTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.root=Path(self.temp.name);self.app=self.root/'app';self.app.mkdir();self.runtime=self.root/'runtime';self.base=self.runtime/'base';self.base.mkdir(parents=True)
        self.files={'svends_i686':b'Original native fixture','libSDL2-2.0.so.0':b'Original SDL fixture','svencoop/dlls/server.so':b'Original game fixture','steam_appid.txt':b'225840\n','svencoop/server.cfg':b'mp_timelimit 20\n'}
        for name,raw in self.files.items():
            path=self.base/name;path.parent.mkdir(parents=True,exist_ok=True);path.write_bytes(raw)
        (self.base/'libSDL2.so').symlink_to('libSDL2-2.0.so.0')
        inventory={name:dict(bytes=len(raw),sha256=hashlib.sha256(raw).hexdigest()) for name,raw in self.files.items()};inventory['libSDL2.so']={'link':'libSDL2-2.0.so.0'}
        (self.runtime/'identity.json').write_text('{"fixture":91431}\n');(self.runtime/'files.json').write_text(json.dumps(inventory))
        for name,value in [('ROOT',self.app),('PROJECT',self.app/'project'),('RECEIPT',self.app/'.tyravex-svencoop-install.json'),('RUNTIME',self.runtime)]:
            patch=mock.patch.object(MODULE,name,value);patch.start();self.addCleanup(patch.stop)
        patch=mock.patch.dict(os.environ,TYRAVEX_DISK_MB='8192');patch.start();self.addCleanup(patch.stop)
    def test_fresh_install_preserves_compiled_alias_and_identity(self):
        MODULE.install();self.assertEqual(os.readlink(MODULE.PROJECT/'libSDL2.so'),'libSDL2-2.0.so.0');self.assertEqual(json.loads(MODULE.RECEIPT.read_bytes())['game'],'svencoop')
    def test_reinstall_retains_owner_configuration_maps_and_addons(self):
        MODULE.install();project=MODULE.PROJECT;(project/'svencoop/server.cfg').write_text('hostname "Owner fixture"\n');(project/'svencoop/maps/owner.bsp').parent.mkdir(parents=True);(project/'svencoop/maps/owner.bsp').write_bytes(b'Original map fixture 91431');(project/'addons').mkdir();(project/'addons/owner.txt').write_text('Original addon fixture')
        MODULE.install();self.assertEqual((project/'svencoop/server.cfg').read_text(),'hostname "Owner fixture"\n');self.assertEqual((project/'svencoop/maps/owner.bsp').read_bytes(),b'Original map fixture 91431');self.assertEqual((project/'addons/owner.txt').read_text(),'Original addon fixture')
    def test_foreign_installation_is_not_converted(self):
        MODULE.PROJECT.mkdir();(MODULE.PROJECT/'owner.txt').write_text('Foreign owner')
        with self.assertRaisesRegex(ValueError,'SVENCOOP_FRESH_INSTALL_REQUIRED'):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Foreign owner')
    def test_project_symlink_is_rejected(self):
        MODULE.PROJECT.symlink_to(self.base,target_is_directory=True)
        with self.assertRaises(ValueError):MODULE.install()
    def test_receipt_symlink_is_rejected(self):
        MODULE.RECEIPT.symlink_to(self.runtime/'identity.json')
        with self.assertRaises(ValueError):MODULE.install()
    def test_owner_symlink_is_rejected_before_copy(self):
        MODULE.install();(MODULE.PROJECT/'owner-link').symlink_to(self.runtime/'identity.json')
        with self.assertRaises(AssertionError):MODULE.install()
    def test_modified_alias_is_rejected_before_copy(self):
        MODULE.install();p=MODULE.PROJECT/'libSDL2.so';p.unlink();p.symlink_to('/proc/1/root/private/never-follow')
        with self.assertRaises(AssertionError):MODULE.install()
    def test_fifo_is_rejected_without_blocking(self):
        MODULE.install();os.mkfifo(MODULE.PROJECT/'owner-fifo')
        with self.assertRaises(AssertionError):MODULE.install()
    def test_modified_pinned_source_cannot_install(self):
        (self.base/'svends_i686').write_bytes(b'Wrong engine')
        with self.assertRaises(AssertionError):MODULE.install()
        self.assertEqual(list(MODULE.PROJECT.iterdir()),[]);self.assertFalse(MODULE.RECEIPT.exists())
    def test_missing_disk_budget_is_rejected(self):
        with mock.patch.dict(os.environ,{},clear=True):
            with self.assertRaises(KeyError):MODULE.install()
    def test_below_minimum_budget_is_rejected(self):
        with mock.patch.dict(os.environ,TYRAVEX_DISK_MB='1'):
            with self.assertRaises(AssertionError):MODULE.install()
    def test_full_disk_does_not_replace_owner_files(self):
        MODULE.install();(MODULE.PROJECT/'owner.txt').write_text('Original owner data')
        with mock.patch.object(MODULE.shutil,'disk_usage',return_value=type('Disk',(),{'free':0})()):
            with self.assertRaisesRegex(ValueError,'SVENCOOP_DISK_LIMIT'):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Original owner data')
    def test_receipt_failure_restores_previous_project(self):
        MODULE.install();(MODULE.PROJECT/'owner.txt').write_text('Original transaction data');before=MODULE.RECEIPT.read_bytes()
        with mock.patch.object(MODULE.os,'replace',side_effect=OSError('Original fixture write failure')):
            with self.assertRaises(OSError):MODULE.install()
        self.assertEqual((MODULE.PROJECT/'owner.txt').read_text(),'Original transaction data');self.assertEqual(MODULE.RECEIPT.read_bytes(),before)
    def test_altered_installation_identity_requires_explicit_recovery(self):
        MODULE.install();receipt=json.loads(MODULE.RECEIPT.read_bytes());receipt['identitySha256']='0'*64;MODULE.RECEIPT.write_text(json.dumps(receipt))
        with self.assertRaises(AssertionError):MODULE.install()

class SourceBoundaryTests(unittest.TestCase):
    def test_all_audio_directories_and_tracker_formats_are_rejected(self):
        for value in ['svencoop/sound/ordinary.wav','svencoop/sound/legacy.aiff','svencoop/sound/track.mod','svencoop/media/tracklist.txt','svencoop/music/track.txt','svencoop/music-reference.cfg']:
            with self.subTest(value=value),self.assertRaises(AssertionError):SOURCE.safe_path(value)
    def test_only_required_client_code_is_accepted(self):
        self.assertEqual(str(SOURCE.safe_path('svencoop/cl_dlls/client.dll')),'svencoop/cl_dlls/client.dll')
        with self.assertRaises(AssertionError):SOURCE.safe_path('svencoop/cl_dlls/client.so')
    def test_absolute_traversal_and_ambiguous_paths_are_rejected(self):
        for value in ['/etc/passwd','../outside','svencoop/../outside','svencoop//maps/foo.bsp','svencoop\\maps\\foo.bsp']:
            with self.subTest(value=value),self.assertRaises(AssertionError):SOURCE.safe_path(value)

if __name__=='__main__':unittest.main(verbosity=2)
