"""Verify filtered range downloads without making any network request."""
import copy
import hashlib
import tempfile
import types
import unittest
import zlib
from pathlib import Path
from unittest.mock import MagicMock, patch

builder = types.ModuleType('srb2_source_fixture')
exec(builder_source, builder.__dict__)
generic = types.ModuleType('native_installer_fixture')
exec(generic_source, generic.__dict__)


class SourceDownloadBoundaries(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.data = b'fixture data without music'
        encoder = zlib.compressobj(wbits=-15)
        self.raw = encoder.compress(self.data) + encoder.flush()
        self.row = {'name': 'srb2.pk3', 'bytes': len(self.data),
                    'compressed': len(self.raw), 'method': 8,
                    'crc32': zlib.crc32(self.data),
                    'sha256': hashlib.sha256(self.data).hexdigest(),
                    'range': {'start': 100, 'end': 99 + len(self.raw),
                              'archiveBytes': 1000,
                              'sha256': hashlib.sha256(self.raw).hexdigest()}}
        self.response = MagicMock()
        self.response.url = 'https://release-assets.githubusercontent.com/fixture'
        self.response.status = 206
        self.response.headers = {'Content-Range': f'bytes 100-{99 + len(self.raw)}/1000'}
        self.response.read.return_value = self.raw
        self.response.__enter__.return_value = self.response
        self.opener = MagicMock()
        self.opener.open.return_value = self.response

    def tearDown(self):
        self.tmp.cleanup()

    def fetch(self, row=None):
        with patch.object(builder, 'BUILD', self.root), patch.object(builder, 'build_opener', return_value=self.opener):
            builder.fetch_asset(row or self.row, 'https://github.com/STJr/SRB2/releases/download/fixture/server.zip')

    def test_exact_verified_range_writes_only_named_asset(self):
        self.fetch()
        self.assertEqual((self.root / 'server/srb2.pk3').read_bytes(), self.data)
        self.response.read.assert_called_once_with(len(self.raw) + 1)
        request = self.opener.open.call_args.args[0]
        self.assertEqual(request.get_header('Range'), f'bytes=100-{99 + len(self.raw)}')

    def test_full_archive_response_is_rejected_before_body_read(self):
        self.response.status = 200
        with self.assertRaisesRegex(ValueError, 'SRB2_RANGE_RESPONSE_INVALID'):
            self.fetch()
        self.response.read.assert_not_called()
        self.assertEqual(list(self.root.iterdir()), [])

    def test_wrong_range_is_rejected_before_body_read(self):
        self.response.headers['Content-Range'] = 'bytes 0-999/1000'
        with self.assertRaisesRegex(ValueError, 'SRB2_RANGE_RESPONSE_INVALID'):
            self.fetch()
        self.response.read.assert_not_called()

    def test_tampered_expansion_is_never_written(self):
        row = copy.deepcopy(self.row)
        row['sha256'] = '0' * 64
        with self.assertRaisesRegex(ValueError, 'SRB2_ASSET_INTEGRITY_INVALID'):
            self.fetch(row)
        self.assertEqual(list(self.root.iterdir()), [])

    def test_music_and_untrusted_hosts_never_start_download(self):
        row = copy.deepcopy(self.row)
        row['name'] = 'music.pk3'
        with self.assertRaisesRegex(ValueError, 'SRB2_ASSET_IDENTITY_INVALID'):
            self.fetch(row)
        self.opener.open.assert_not_called()
        for url in ('http://github.com/file', 'https://github.com.example.com/file',
                    'https://user@github.com/file', 'https://github.com:444/file'):
            with self.subTest(url=url), self.assertRaises(ValueError):
                builder.trusted(url)

    def test_generic_installer_requires_compiled_source_runtime_before_http(self):
        with patch.object(generic, 'build_opener') as opener:
            with self.assertRaisesRegex(ValueError, 'NATIVE_SOURCE_RUNTIME_REQUIRED'):
                generic.download({'format': 'embedded-source'}, self.root / 'artifact')
        opener.assert_not_called()
        self.assertEqual(list(self.root.iterdir()), [])


unittest.main()
