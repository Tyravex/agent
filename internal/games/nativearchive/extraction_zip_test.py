import io
import stat
import struct
import tempfile
import unittest
import warnings
import zipfile
from pathlib import Path
from install_test import installer


class ZipBoundaryTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.policy = {'format': 'zip', 'maxEntries': 32, 'maxUnpackedBytes': 4096}
        self.sequence = 0

    def archive(self, entries, compression=zipfile.ZIP_DEFLATED):
        path = self.root/'input.zip'
        with warnings.catch_warnings(), zipfile.ZipFile(path, 'w', compression=compression) as archive:
            warnings.simplefilter('ignore', UserWarning)
            for name, mode, body in entries:
                info = zipfile.ZipInfo(name)
                info.create_system = 3
                info.external_attr = mode << 16
                info.compress_type = compression
                archive.writestr(info, body)
        return path

    def extract(self, path, policy=None, binary='bin/server'):
        self.sequence += 1
        target = self.root/f'stage-{self.sequence}'
        target.mkdir()
        installer.extract_verified(path, target, policy or self.policy, binary)
        return target

    def test_only_reviewed_binary_is_executable_and_vendor_license_is_preserved(self):
        path = self.archive([('bin/server',stat.S_IFREG|0o4777,b'fixture'),('LICENSE',stat.S_IFREG|0o777,b'vendor'),('install.sh',stat.S_IFREG|0o777,b'never executed')])
        target = self.extract(path)
        self.assertEqual((target/'LICENSE').read_bytes(), b'vendor')
        self.assertEqual(stat.S_IMODE((target/'bin/server').stat().st_mode), 0o755)
        self.assertEqual(stat.S_IMODE((target/'install.sh').stat().st_mode), 0o644)

    def test_rejects_paths_and_normalized_duplicates_before_writing(self):
        for name in ['../escape','/absolute','./../escape','a/../b','a//b','a\\b','C:/file','bad\nname']:
            with self.subTest(name=name), self.assertRaises(ValueError):
                self.extract(self.archive([(name,stat.S_IFREG|0o644,b'x')]))
        with self.assertRaisesRegex(ValueError,'DUPLICATE'):
            self.extract(self.archive([('bin/server',stat.S_IFREG,b'one'),('./bin/server',stat.S_IFREG,b'two')]))
        self.assertFalse((self.root.parent/'escape').exists())

    def test_rejects_null_truncation_in_central_directory_name(self):
        path=self.archive([('bin/serverX',stat.S_IFREG,b'fixture')])
        path.write_bytes(path.read_bytes().replace(b'bin/serverX',b'bin/server\0'))
        with self.assertRaisesRegex(ValueError,'PATH_INVALID'):
            self.extract(path)

    def test_rejects_special_entries_and_mismatched_directory_types(self):
        for name,mode,body in [('link',stat.S_IFLNK,b'../../escape'),('fifo',stat.S_IFIFO,b''),('device',stat.S_IFCHR,b''),('block',stat.S_IFBLK,b''),('wrong',stat.S_IFDIR,b''),('dir/',stat.S_IFREG,b''),('dir/',stat.S_IFDIR,b'payload')]:
            with self.subTest(name=name,mode=mode), self.assertRaises(ValueError):
                self.extract(self.archive([(name,mode,body)]))

    def test_entry_count_and_unpacked_output_are_bounded(self):
        path=self.archive([('a',stat.S_IFREG,b'x'),('b',stat.S_IFREG,b'x')])
        with self.assertRaisesRegex(ValueError,'ENTRY_LIMIT'):
            self.extract(path,{**self.policy,'maxEntries':1})
        path=self.archive([('bin/server',stat.S_IFREG,b'x'*1000000)])
        with self.assertRaisesRegex(ValueError,'UNPACK_LIMIT'):
            self.extract(path)

    def test_rejects_unsupported_compression_encryption_prefix_crc_and_truncation(self):
        path=self.archive([('bin/server',stat.S_IFREG,b'fixture')],zipfile.ZIP_BZIP2)
        with self.assertRaisesRegex(ValueError,'TYPE_INVALID'):self.extract(path)
        original=self.archive([('bin/server',stat.S_IFREG,b'fixture')],zipfile.ZIP_STORED).read_bytes()
        encrypted=bytearray(original)
        local=encrypted.index(b'PK\x03\x04');central=encrypted.index(b'PK\x01\x02')
        encrypted[local+6:local+8]=struct.pack('<H',1)
        encrypted[central+8:central+10]=struct.pack('<H',1)
        for content in [bytes(encrypted),b'MZ'+original,original[:-16],original.replace(b'fixture',b'corrupt')]:
            path.write_bytes(content)
            with self.assertRaises((ValueError,zipfile.BadZipFile,RuntimeError,EOFError)):self.extract(path)

    def test_missing_empty_and_existing_binary_are_rejected(self):
        for name,body in [('other',b'fixture'),('bin/server',b'')]:
            with self.subTest(name=name),self.assertRaisesRegex(ValueError,'BINARY_MISSING'):
                self.extract(self.archive([(name,stat.S_IFREG,body)]))
        path=self.archive([('bin/server',stat.S_IFREG,b'fixture')])
        target=self.root/'owner';(target/'bin').mkdir(parents=True)
        (target/'bin/server').write_bytes(b'owner file')
        with self.assertRaises(FileExistsError):installer.extract_verified(path,target,self.policy,'bin/server')
        self.assertEqual((target/'bin/server').read_bytes(),b'owner file')


if __name__ == '__main__':
    unittest.main()
