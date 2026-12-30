"""A two-package game must never expose a half-installed project."""
import copy
import json
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch
import zipfile
import install as installer


class SupportArtifactBoundaryTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name)
        self.recipe=json.loads(Path(__file__).with_name('recipes').joinpath('cs2d.json').read_bytes())
        self.server=self.root/'server.zip';self.client=self.root/'client.zip'
        with zipfile.ZipFile(self.server,'w') as z:z.writestr('cs2d_dedicated',b'server')
        with zipfile.ZipFile(self.client,'w') as z:
            z.writestr('CS2D',b'client');z.writestr('maps/de_dust2.map',b'map')
    def download(self,policy,target):
        shutil.copyfile(self.client if policy==self.recipe['supportArtifact'] else self.server,target)
    def test_two_verified_packages_commit_together(self):
        with patch.object(installer,'download',side_effect=self.download):installer.install(self.recipe,self.root)
        project=self.root/'project';self.assertEqual((project/'cs2d_dedicated').read_bytes(),b'server')
        self.assertEqual((project/'maps/de_dust2.map').read_bytes(),b'map')
        self.assertEqual((project/'CS2D').stat().st_mode&0o777,0o644)
        self.assertEqual((project/'cs2d_dedicated').stat().st_mode&0o777,0o755)
    def test_support_failure_never_commits_partial_game(self):
        def fail(policy,target):
            if policy==self.recipe['supportArtifact']:raise ValueError('NATIVE_ARTIFACT_INTEGRITY_FAILED')
            self.download(policy,target)
        with patch.object(installer,'download',side_effect=fail),self.assertRaises(ValueError):installer.install(self.recipe,self.root)
        self.assertFalse((self.root/'project').exists());self.assertFalse(list(self.root.glob('.native-install-*')))
    def test_collisions_reject_the_whole_transaction(self):
        with zipfile.ZipFile(self.client,'a') as z:z.writestr('cs2d_dedicated',b'replacement')
        with patch.object(installer,'download',side_effect=self.download),self.assertRaises(FileExistsError):installer.install(self.recipe,self.root)
        self.assertFalse((self.root/'project').exists())
