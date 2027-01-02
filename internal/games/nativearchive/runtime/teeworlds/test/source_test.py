"""A complete bounded inventory is verified before any source file is written."""
from contextlib import ExitStack
from pathlib import Path
import hashlib
import stat
import tempfile
import unittest
import warnings
import zipfile
from unittest.mock import patch
import source as builder

class SourceTests(unittest.TestCase):
    def setUp(self):
        self.temporary=tempfile.TemporaryDirectory();self.addCleanup(self.temporary.cleanup)
        self.root=Path(self.temporary.name);self.package=self.root/'source.zip';self.output=self.root/'out'
    def fixture(self,kind='valid'):
        sizes=[1]*362
        for i in range(3):sizes[i]=1024**2
        sizes[3]+=3220739-sum(sizes)
        rows=[{'path':f'source/src/test/file-{i}.c','kind':'source','bytes':size,'sha256':hashlib.sha256(b'x'*size).hexdigest()} for i,size in enumerate(sizes)]
        with warnings.catch_warnings(),zipfile.ZipFile(self.package,'w',compression=zipfile.ZIP_DEFLATED) as archive:
            warnings.simplefilter('ignore',UserWarning)
            for index,row in enumerate(rows):
                name=rows[0]['path'] if kind=='duplicate' and index==1 else row['path']
                if kind=='traversal' and index==1:name='source/../escape.c'
                if kind=='unknown' and index==1:name='source/src/test/unknown.c'
                info=zipfile.ZipInfo(name);info.create_system=3;info.compress_type=zipfile.ZIP_DEFLATED
                info.external_attr=((stat.S_IFLNK if kind=='symlink' and index==1 else stat.S_IFREG)|0o644)<<16
                archive.writestr(info,b'x'*row['bytes'])
        digest=hashlib.sha256(self.package.read_bytes()).hexdigest()
        identity={'sourceCommit':builder.SOURCE_COMMIT,'mapsCommit':builder.MAPS_COMMIT,'noAudioPayload':True,
                  'package':{'url':builder.URL,'format':'zip','bytes':self.package.stat().st_size,'sha256':digest,
                             'maxEntries':362,'maxUnpackedBytes':3220739},'files':rows}
        stack=ExitStack();self.addCleanup(stack.close)
        stack.enter_context(patch.object(builder,'SIZE',self.package.stat().st_size));stack.enter_context(patch.object(builder,'SHA',digest))
        return identity
    def test_exact_package_extracts_without_network_or_execution(self):
        identity=self.fixture()
        with patch.object(builder,'build_opener') as network:builder.extract(identity,self.package,self.output)
        network.assert_not_called();self.assertEqual(len(list(self.output.rglob('*.c'))),362)
    def test_unsafe_inventory_rejects_before_writing(self):
        for kind in ['duplicate','traversal','unknown','symlink']:
            with self.subTest(kind=kind):
                identity=self.fixture(kind)
                with self.assertRaises(ValueError):builder.extract(identity,self.package,self.output)
                self.assertFalse(self.output.exists())
    def test_late_member_hash_failure_still_writes_nothing(self):
        identity=self.fixture();identity['files'][-1]['sha256']='0'*64
        with self.assertRaises(ValueError):builder.extract(identity,self.package,self.output)
        self.assertFalse(self.output.exists())
    def test_global_package_identity_is_required(self):
        identity=self.fixture();self.package.write_bytes(self.package.read_bytes()+b'x')
        with self.assertRaises(ValueError):builder.extract(identity,self.package,self.output)
        self.assertFalse(self.output.exists())
    def test_media_and_parent_paths_never_pass_the_positive_identity(self):
        for name in ['source/music/theme.ogg','source/src/sound/file.c','source/../file.c','data/maps/unknown.map']:
            identity=self.fixture();identity['files'][0]['path']=name
            with self.subTest(name=name),self.assertRaises(ValueError):builder.validate_identity(identity)
    def test_untrusted_or_plaintext_origins_reject(self):
        for url in ['http://127.0.0.1/secret','https://github.com/other/source.zip','https://user:pass@release-assets.githubusercontent.com/file','https://release-assets.githubusercontent.com.evil.test/file']:
            with self.subTest(url=url),self.assertRaises(ValueError):builder.trusted(url)
