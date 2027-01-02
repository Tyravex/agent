"""No-network checks of pinned package extraction boundaries."""
from pathlib import Path
import copy
import hashlib
import stat
import tempfile
import tarfile
import unittest
import warnings
import zipfile
from unittest.mock import patch
import source as builder

class PackageBoundaries(unittest.TestCase):
    def setUp(self):
        self.temporary=tempfile.TemporaryDirectory();self.addCleanup(self.temporary.cleanup)
        self.root=Path(self.temporary.name);self.package=self.root/'assets.zip';self.output=self.root/'out'
        self.rows=[{'path':f'tracks/test/{i}.xml','bytes':1,'sha256':hashlib.sha256(b'x').hexdigest()} for i in range(4101)]

    def fixture(self,kind='valid'):
        with warnings.catch_warnings(), zipfile.ZipFile(self.package,'w',compression=zipfile.ZIP_DEFLATED) as package:
            warnings.simplefilter('ignore',UserWarning)
            for index,row in enumerate(self.rows):
                name=self.rows[0]['path'] if kind=='duplicate' and index==1 else row['path']
                if kind=='unknown' and index==0:name='tracks/test/extra.xml'
                info=zipfile.ZipInfo(name);info.create_system=3;info.compress_type=zipfile.ZIP_DEFLATED
                info.external_attr=((stat.S_IFLNK if kind=='symlink' and index==0 else stat.S_IFREG)|0o644)<<16
                package.writestr(info,b'y' if kind=='changed-file' and index==0 else b'x')
        return {'assets':self.rows,'assetPackage':{'url':builder.ASSET_PACKAGE_URL,'sha256':hashlib.sha256(self.package.read_bytes()).hexdigest(),'bytes':self.package.stat().st_size,'format':'zip','maxEntries':4101,'maxUnpackedBytes':4101}}

    def test_exact_positive_package_extracts_and_does_not_fetch_anything(self):
        identity=self.fixture()
        with patch.object(builder,'build_opener') as network:builder.extract_assets(identity,self.package,self.output)
        network.assert_not_called();self.assertEqual(len(list(self.output.rglob('*.xml'))),4101)

    def test_duplicate_unknown_and_linked_entries_reject_before_writing(self):
        for kind in ['duplicate','unknown','symlink']:
            with self.subTest(kind=kind):
                identity=self.fixture(kind)
                with self.assertRaises(ValueError):builder.extract_assets(identity,self.package,self.output)
                self.assertFalse(self.output.exists())

    def test_per_file_checksum_is_required_even_with_a_valid_container_digest(self):
        identity=self.fixture('changed-file')
        with self.assertRaises(ValueError):builder.extract_assets(identity,self.package,self.output)
        self.assertFalse(self.output.exists())

    def test_container_checksum_is_required_before_extraction(self):
        identity=self.fixture();identity['assetPackage']['sha256']='0'*64
        with self.assertRaises(ValueError):builder.extract_assets(identity,self.package,self.output)
        self.assertFalse(self.output.exists())

    def test_noncanonical_media_and_untrusted_origins_are_rejected(self):
        for name in ['../bad.xml','music/theme.ogg','music/theme.music','tracks/music/file.xml','tracks//file.xml','sfx/extra.xml']:
            with self.subTest(name=name),self.assertRaises(ValueError):builder.validate_asset({'path':name,'bytes':1,'sha256':'a'*64})
        for url in ['http://127.0.0.1/secret','https://github.com/other/asset.zip','https://release-assets.githubusercontent.com.evil.test/file','https://user:pass@release-assets.githubusercontent.com/file']:
            with self.subTest(url=url),self.assertRaises(ValueError):builder.trusted_package(url)
        with patch.object(builder,'build_opener') as network,self.assertRaises(ValueError):
            builder.fetch_package({'url':'https://example.com/data.zip','bytes':1,'sha256':'a'*64},self.package)
        network.assert_not_called()

    def test_entire_source_inventory_is_checked_before_extracting_any_member(self):
        # A tiny fake archive exercises the production preflight without copying
        # a second 98 MB source tree into every unit-test worker.
        from unittest.mock import MagicMock
        data = b'isolated source archive fixture'
        digest = hashlib.sha256(data).hexdigest()
        identity = {'sourceCommit': builder.SOURCE_COMMIT, 'sourceArchive': {
            'url': builder.SOURCE_URL, 'sha256': digest, 'bytes': len(data),
            'entries': 4486, 'maxUnpackedBytes': 97841311}}
        prefix = 'stk-code-' + builder.SOURCE_COMMIT
        for kind in ['traversal', 'duplicate', 'symlink', 'fifo', 'audio', 'wrong-root']:
            with self.subTest(kind=kind):
                members = [tarfile.TarInfo(prefix + '/file-' + str(i)) for i in range(4486)]
                members[0].size = 97841311
                last = members[-1]
                if kind == 'traversal': last.name = prefix + '/../escape'
                if kind == 'duplicate': last.name = members[0].name
                if kind == 'symlink': last.type = tarfile.SYMTYPE
                if kind == 'fifo': last.type = tarfile.FIFOTYPE
                if kind == 'audio': last.name = prefix + '/music/theme.ogg'
                if kind == 'wrong-root': last.name = 'other-root/file'
                archive = MagicMock()
                archive.__enter__.return_value = archive
                archive.getmembers.return_value = members
                with patch.object(builder, 'SOURCE_BYTES', len(data)), \
                     patch.object(builder, 'SOURCE_SHA', digest), \
                     patch.object(builder.tarfile, 'open', return_value=archive), \
                     self.assertRaises(ValueError):
                    builder.extract_source(identity, data, self.output)
                archive.extractfile.assert_not_called()
                self.assertFalse(self.output.exists())
