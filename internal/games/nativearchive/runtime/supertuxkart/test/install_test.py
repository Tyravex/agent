"""Real Linux file-boundary tests; fixture metadata does not execute the game."""
from pathlib import Path
import importlib.util
import json
import os
import shutil
import tempfile
import unittest

REVIEW = Path(__file__).parent
spec = importlib.util.spec_from_file_location('stk_install_draft', Path(__import__('install').__file__))
installer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(installer)


@unittest.skipUnless(os.name == 'posix', 'Requires actual Linux directory-descriptor semantics')
class InstallationTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.base = Path(self.temporary.name)
        self.root = self.base / 'app'; self.root.mkdir()
        self.runtime = self.base / 'runtime'; self.runtime.mkdir()
        self.control = self.runtime / 'control'; self.control.mkdir()
        shutil.copyfile(Path(__import__('bounded_file').__file__).parent / 'bounded_file.py', self.control / 'bounded_file.py')
        self.engine = self.runtime / 'supertuxkart'; self.engine.write_bytes(b'\x7fELFfixture-only')
        self.identity = self.runtime / '.tyravex-identity.json'
        self.identity.write_text(json.dumps({'sourceCommit':installer.SOURCE_COMMIT,
            'sourceArchive':{'sha256':installer.SOURCE_SHA},'assetPackage':{'fixture':'compiled-data'},'assetRevision':18614,'noAudioPayload':True}))
        self.recipe = {'id':'supertuxkart','eggKey':'tyravex.supertuxkart.server','binary':'bin/supertuxkart',
            'artifact':{'sha256':installer.SOURCE_SHA,'format':'tar.gz'},'supportArtifact':{'fixture':'compiled-data'}}

    def install(self):
        installer.install(self.recipe,self.root,self.runtime)

    def test_fresh_install_writes_only_fixed_markers_and_readme(self):
        self.install(); project=self.root/'project'
        self.assertEqual(json.loads((project/installer.MARKER).read_bytes()),installer.IDENTITY)
        self.assertEqual((project/'bin/supertuxkart').read_bytes(),installer.PLACEHOLDER)
        self.assertFalse((project/'server_config.xml').exists())
        self.assertEqual((project/installer.MARKER).stat().st_mode&0o777,0o600)

    def test_identified_reinstall_preserves_owner_files_and_config_inode(self):
        self.install();project=self.root/'project';config=project/'server_config.xml'
        config.write_bytes(b'<server-config version="6"><owner/></server-config>');before=config.stat().st_ino
        (project/'owner.txt').write_text('retained');self.install()
        self.assertEqual(config.stat().st_ino,before)
        self.assertEqual(config.read_bytes(),b'<server-config version="6"><owner/></server-config>')
        self.assertEqual((project/'owner.txt').read_text(),'retained')

    def test_foreign_project_is_preserved_and_rejected(self):
        project=self.root/'project';project.mkdir();(project/'owner.txt').write_text('retained')
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(list(project.iterdir()),[project/'owner.txt'])

    def test_symlink_project_is_rejected(self):
        outside=self.base/'outside';outside.mkdir();(self.root/'project').symlink_to(outside,target_is_directory=True)
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(list(outside.iterdir()),[])

    def test_reinstall_rejects_linked_bin_without_writing_outside(self):
        self.install();project=self.root/'project';shutil.rmtree(project/'bin');outside=self.base/'outside';outside.mkdir()
        (project/'bin').symlink_to(outside,target_is_directory=True)
        with self.assertRaises(OSError):self.install()
        self.assertEqual(list(outside.iterdir()),[])

    def test_reinstall_rejects_linked_launcher_without_writing_target(self):
        self.install();binary=self.root/'project/bin/supertuxkart';binary.unlink();outside=self.base/'outside';outside.write_bytes(b'retained')
        binary.symlink_to(outside)
        with self.assertRaises(OSError):self.install()
        self.assertEqual(outside.read_bytes(),b'retained')

    def test_linked_marker_is_not_a_valid_installation_identity(self):
        self.install();marker=self.root/'project'/installer.MARKER;raw=marker.read_bytes();marker.unlink()
        outside=self.base/'marker';outside.write_bytes(raw);marker.symlink_to(outside)
        with self.assertRaises(ValueError):self.install()

    def test_unknown_marker_is_preserved_and_rejected(self):
        self.install();marker=self.root/'project'/installer.MARKER;marker.write_bytes(b'{}')
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(marker.read_bytes(),b'{}')

    def test_wrong_compiled_artifact_is_rejected_before_project_write(self):
        self.recipe['artifact']['sha256']='a'*64
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(list(self.root.iterdir()),[])

    def test_non_elf_runtime_is_rejected_before_project_write(self):
        self.engine.write_bytes(b'not an ELF')
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(list(self.root.iterdir()),[])

    def test_fifo_is_rejected_without_blocking(self):
        self.engine.unlink();os.mkfifo(self.engine)
        with self.assertRaises(ValueError):self.install()
        self.assertEqual(list(self.root.iterdir()),[])


if __name__ == '__main__':
    unittest.main(verbosity=2)
