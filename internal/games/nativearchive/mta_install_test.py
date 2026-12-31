"""A third-package failure must never publish a partial server or touch owner data."""
import copy
import io
import json
from pathlib import Path
import shutil
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile
import install as installer


class MTAInstallBoundary(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup);self.root=Path(temporary.name)
        self.recipe=json.loads(Path(__file__).with_name('recipes').joinpath('multi-theft-auto.json').read_bytes())
        self.server=self.root/'server.tar.gz';self.config=self.root/'config.tar.gz';self.resources=self.root/'resources.zip'
        for target,files in [(self.server,{'multitheftauto_linux_x64/mta-server64':b'native fixture','multitheftauto_linux_x64/mods/deathmatch/.marker':b''}),(self.config,{'baseconfig/mtaserver.conf':b'<config/>','baseconfig/acl.xml':b'<acl/>','baseconfig/vehiclecolors.conf':b'vendor colors'})]:
            with tarfile.open(target,'w:gz') as archive:
                for name,data in files.items():
                    info=tarfile.TarInfo(name);info.size=len(data);archive.addfile(info,io.BytesIO(data))
        with zipfile.ZipFile(self.resources,'w') as archive:archive.writestr('README.md',b'vendor documentation');archive.writestr('[gamemodes]/play/meta.xml',b'<meta/>')

    def download(self,policy,target):
        source=self.resources if policy==self.recipe['supportArtifact'] else self.config if policy==self.recipe['configurationArtifact'] else self.server
        shutil.copyfile(source,target)

    def test_three_packages_publish_as_one_project(self):
        with patch.object(installer,'download',side_effect=self.download):installer.install(self.recipe,self.root)
        project=self.root/'project/multitheftauto_linux_x64';self.assertEqual((project/'mta-server64').read_bytes(),b'native fixture')
        self.assertEqual((project/'mods/deathmatch/mtaserver.conf').read_bytes(),b'<config/>')
        self.assertTrue((project/'mods/deathmatch/resources/[gamemodes]/play/meta.xml').is_file())
        self.assertEqual((project/'mods/deathmatch/acl.xml').stat().st_mode&0o777,0o600)

    def test_each_support_failure_leaves_no_committed_project(self):
        for failed in ['supportArtifact','configurationArtifact']:
            def download(policy,target):
                if policy==self.recipe[failed]:raise ValueError('NATIVE_ARTIFACT_INTEGRITY_FAILED')
                self.download(policy,target)
            with patch.object(installer,'download',side_effect=download),self.assertRaises(ValueError):installer.install(self.recipe,self.root)
            self.assertFalse((self.root/'project').exists());self.assertFalse(list(self.root.glob('.native-install-*')))

    def test_existing_owner_project_is_never_replaced(self):
        project=self.root/'project';project.mkdir();marker=project/'owner';marker.write_bytes(b'owner')
        with patch.object(installer,'download',side_effect=self.download),self.assertRaises(ValueError):installer.install(self.recipe,self.root)
        self.assertEqual(marker.read_bytes(),b'owner')


if __name__=='__main__':unittest.main()
