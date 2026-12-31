"""Exercise the shared Linux file boundary with the real open.mp transform."""
from pathlib import Path
import os
import stat
import tempfile
import unittest

namespace={};games=Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('openmp.py').read_text(),namespace)

@unittest.skipUnless(os.name=='posix','Descriptor boundary requires Linux')
class OpenMPBoundary(unittest.TestCase):
    def setUp(self):
        temp=tempfile.TemporaryDirectory();self.addCleanup(temp.cleanup);self.root=Path(temp.name);self.target=self.root/'config.json'
    def configure(self):namespace['configure_openmp'](self.root,{'SERVER_NAME':'Test','MAX_PLAYERS':'8','LAN_ONLY':'true'},'32174')
    def test_private_atomic_write_and_restart(self):
        self.target.write_bytes(b'{"game":{"weather":7},"network":{"port":1}}')
        self.configure();raw=self.target.read_bytes();self.assertIn(b'"weather": 7',raw);self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        self.configure();self.assertEqual(self.target.read_bytes(),raw)
    def test_bad_owner_bytes_are_preserved(self):
        for raw in [b'{"network":{},"network":{}}',b'\xff',b'x'*131073]:
            self.target.write_bytes(raw)
            with self.assertRaises((ValueError,OSError,UnicodeError)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)
    def test_links_and_fifos_do_not_escape_or_block(self):
        outside=self.root/'outside';outside.write_bytes(b'owner data');self.target.symlink_to(outside)
        with self.assertRaises((OSError,ValueError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner data');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((OSError,ValueError)):self.configure()

if __name__=='__main__':unittest.main()
