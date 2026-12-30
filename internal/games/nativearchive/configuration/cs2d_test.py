from pathlib import Path
import tempfile
import unittest

namespace={}
games=Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('cs2d.py').read_text(),namespace)


class CS2DConfigurationTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);(self.root/'sys').mkdir()
        self.values={'SERVER_NAME':'Test {game}', 'MAX_PLAYERS':'12','LAN_ONLY':'true'}
    def configure(self):namespace['configure_cs2d'](self.root,self.root,self.values,'32170')
    def test_restores_managed_values_and_keeps_owner_rules(self):
        file=self.root/'sys/server.cfg';file.write_text('sv_name old\n sv_hostport 1\nsv_hostport 2\nsv_map de_dust2\nmp_roundtime 7\n')
        self.configure();raw=file.read_text()
        self.assertEqual(raw.count('sv_hostport'),1);self.assertIn('sv_hostport 32170',raw)
        self.assertIn('sv_name "Test {game}"',raw);self.assertIn('sv_lan 1',raw)
        self.assertIn('sv_map de_dust2',raw);self.assertIn('mp_roundtime 7',raw)
        self.values['LAN_ONLY']='false';self.configure();self.assertIn('sv_lan 0',file.read_text())
    def test_rejects_command_separators_and_links(self):
        for value in ['bad;sv_hostport 1','bad"','bad\\','bad\nname','bad\tname']:
            self.values['SERVER_NAME']=value
            with self.assertRaises(ValueError):self.configure()
        self.values['SERVER_NAME']='safe'
        file=self.root/'sys/server.cfg';outside=self.root/'outside';outside.write_bytes(b'owner')
        file.symlink_to(outside)
        with self.assertRaises(OSError):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner')
    def test_bounded_utf8_configuration(self):
        file=self.root/'sys/server.cfg'
        for raw in [b'\xff',b'x'*131073]:
            file.write_bytes(raw)
            with self.assertRaises((ValueError,UnicodeError)):self.configure()
            self.assertEqual(file.read_bytes(),raw)
