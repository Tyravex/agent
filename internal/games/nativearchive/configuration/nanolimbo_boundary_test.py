"""Exercise the shared descriptor boundary with real NanoLimbo configuration transforms."""
from pathlib import Path
import os
import stat
import tempfile
import unittest
import zipfile

from extraction_jar import extract_jar_verified
from install import safe_member_name

namespace = {}
games = Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(), namespace)
exec(Path(__file__).with_name('nanolimbo.py').read_text(), namespace)


@unittest.skipUnless(os.name == 'posix', 'Descriptor primitives require Linux')
class NanoLimboFileBoundary(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.target = self.root/'settings.yml'

    def configure(self):
        namespace['configure_nanolimbo'](self.root, {'SERVER_NAME':'Lobby "ż"', 'MAX_PLAYERS':'16'}, '32173')

    def test_atomic_private_owner_configuration_and_repeat_start(self):
        self.target.write_bytes(b'dimension: OVERWORLD\nbind:\n  port: 1\n  ip: localhost\n')
        self.configure()
        content = self.target.read_bytes()
        self.assertIn(b'dimension: OVERWORLD\n',content)
        self.assertIn(b'  port: 32173\n',content)
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode), 0o600)
        self.configure()
        self.assertEqual(self.target.read_bytes(),content)
        self.assertEqual(list(self.root.iterdir()),[self.target])

    def test_invalid_or_oversized_owner_data_is_not_overwritten(self):
        for raw in [b'bind:\n  port: 1\nbind:\n  port: 2\n', b'quoted:\n\tvalue: no\n', b'x'*131073, b'\xff', b'...\n']:
            self.target.write_bytes(raw)
            with self.subTest(raw=raw[:30]), self.assertRaises((ValueError,OSError,UnicodeError)):
                self.configure()
            self.assertEqual(self.target.read_bytes(),raw)

    def test_link_and_fifo_are_rejected_without_touching_other_files(self):
        outside = self.root/'outside'
        outside.write_bytes(b'owner data')
        self.target.symlink_to(outside)
        with self.assertRaises(OSError): self.configure()
        self.assertEqual(outside.read_bytes(),b'owner data')
        self.target.unlink()
        os.mkfifo(self.target)
        with self.assertRaises((OSError,ValueError)): self.configure()
        self.assertTrue(stat.S_ISFIFO(self.target.lstat().st_mode))

    def test_exact_java_entrypoint_is_required_before_publishing_jar(self):
        archive = self.root/'input.jar'
        destination = self.root/'installed'
        destination.mkdir()
        artifact = {'maxEntries':10,'maxUnpackedBytes':1024,'mainClass':'ua.nanit.limbo.NanoLimbo'}
        for manifest in ['Main-Class: Other.Class\n', 'Main-Class: ua.nanit.limbo.NanoLimbo\nMain-Class: ua.nanit.limbo.NanoLimbo\n']:
            with zipfile.ZipFile(archive,'w') as stream:
                stream.writestr('META-INF/MANIFEST.MF',manifest)
            with self.assertRaises(ValueError):
                extract_jar_verified(archive,destination,artifact,'server.jar',safe_member_name)
            self.assertFalse(any(destination.iterdir()))
        with zipfile.ZipFile(archive,'w') as stream:
            stream.writestr('META-INF/MANIFEST.MF','Main-Class: ua.nanit.limbo.NanoLimbo\r\n')
        extract_jar_verified(archive,destination,artifact,'server.jar',safe_member_name)
        self.assertEqual((destination/'server.jar').read_bytes(),archive.read_bytes())


if __name__ == '__main__':
    unittest.main()
