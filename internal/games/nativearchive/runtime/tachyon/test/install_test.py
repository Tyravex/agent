import copy,hashlib,json,os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
import install

@unittest.skipIf(os.name=='nt','Linux file-boundary acceptance runs separately')
class InstallerTests(unittest.TestCase):
    def fixture(self,name):
        root=Path(name);data=root/'data';runtime=root/'runtime';data.mkdir();runtime.mkdir();(runtime/'control').mkdir()
        import shutil,bounded_file
        shutil.copyfile(bounded_file.__file__,runtime/'control/bounded_file.py')
        raw=b'fixed original test jar';sha=hashlib.sha256(raw).hexdigest();(runtime/'server.jar').write_bytes(raw)
        (runtime/'.tyravex-identity.json').write_text(json.dumps({'sourceCommit':install.SOURCE_COMMIT,'noAudioPayload':True}))
        recipe={'id':'tachyon','eggKey':'tyravex.tachyon.server','binary':'bin/TachyonsCEServer.jar','artifact':copy.deepcopy(install.ARTIFACT)}
        recipe['artifact']['sha256']=sha
        return data,runtime,recipe,sha
    def test_empty_install_and_recognized_reinstall_preserve_owner_data(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name)
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',recipe['artifact']):
                install.install(recipe,root,runtime);owner=root/'project/owner.txt';owner.write_text('keep');install.install(recipe,root,runtime)
                self.assertEqual(owner.read_text(),'keep')
    def test_foreign_project_is_preserved(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name);(root/'project').mkdir();(root/'project/owner').write_text('keep')
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',recipe['artifact']),self.assertRaises(ValueError):install.install(recipe,root,runtime)
            self.assertEqual((root/'project/owner').read_text(),'keep')
    def test_modified_engine_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name);(runtime/'server.jar').write_bytes(b'modified')
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',recipe['artifact']),self.assertRaises(ValueError):install.install(recipe,root,runtime)
    def test_changed_artifact_origin_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name);expected=copy.deepcopy(recipe['artifact']);recipe['artifact']['url']='http://127.0.0.1/'
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',expected),self.assertRaises(ValueError):install.install(recipe,root,runtime)
    def test_project_symlink_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name);(root/'outside').mkdir();(root/'project').symlink_to(root/'outside')
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',recipe['artifact']),self.assertRaises(ValueError):install.install(recipe,root,runtime)
    def test_runtime_identity_requires_server_only_flag(self):
        with tempfile.TemporaryDirectory() as name:
            root,runtime,recipe,sha=self.fixture(name);(runtime/'.tyravex-identity.json').write_text(json.dumps({'sourceCommit':install.SOURCE_COMMIT,'noAudioPayload':False}))
            with patch.object(install,'SOURCE_SHA',sha),patch.object(install,'ARTIFACT',recipe['artifact']),self.assertRaises(ValueError):install.install(recipe,root,runtime)
