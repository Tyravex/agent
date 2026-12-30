import json, os, tempfile, unittest
from pathlib import Path
from configuration.impostor import configure_impostor
from configuration import impostor
exec((Path(__file__).parents[2] / 'nativeruntime/bounded_file.py').read_text(), impostor.__dict__)


class ImpostorConfigurationTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory();self.addCleanup(self.tmp.cleanup);self.root = Path(self.tmp.name)
    def test_allocated_endpoints_and_owner_options(self):
        p=self.root/'config.json'
        p.write_text(json.dumps({'server': {'listenport':1,'PublicPort':2,'Custom':'retained'},'HttpServer':{'ListenPort':5,'Enabled':False},'AntiCheat':{'Enabled':True}}))
        configure_impostor(self.root, '192.0.2.31', '32170')
        settings=json.loads(p.read_bytes())
        self.assertEqual(settings['Server'],dict(Custom='retained',PublicIp='192.0.2.31',PublicPort=32170,ListenIp='0.0.0.0',ListenPort=32170))
        self.assertEqual(settings['HttpServer']['ListenPort'],32170)
        self.assertTrue(settings['HttpServer']['Enabled']);self.assertTrue(settings['AntiCheat']['Enabled'])
        self.assertEqual(os.environ['IMPOSTOR_Server__PublicPort'],'32170')
        configure_impostor(self.root, '192.0.2.32', '32171')
        self.assertEqual(json.loads(p.read_bytes())['Server']['PublicIp'],'192.0.2.32')
    def test_ambiguous_or_extra_listeners_do_not_overwrite(self):
        p=self.root/'config.json'
        for raw in [b'{"Server":{},"server":{}}',b'{"Server:ListenPort":1}',b'{"Kestrel":{}}',b'{"urls":"http://*:1234"}',b'{"Server":[]}',b'{"AntiCheat":{"Enabled":true,"enabled":false}}',b'{"x":NaN}',b'[]']:
            with self.subTest(raw=raw):
                p.write_bytes(raw)
                with self.assertRaises((ValueError,TypeError)):configure_impostor(self.root,'192.0.2.31','32170')
                self.assertEqual(p.read_bytes(),raw)
    def test_links_and_oversize_rejected(self):
        p=self.root/'config.json';other=self.root/'owner';other.write_bytes(b'{}');p.symlink_to(other)
        with self.assertRaises(OSError):configure_impostor(self.root,'192.0.2.31','32170')
        self.assertEqual(other.read_bytes(),b'{}');p.unlink();p.write_bytes(b' '*131073)
        with self.assertRaises(ValueError):configure_impostor(self.root,'192.0.2.31','32170')
    def test_invalid_advertised_address(self):
        for address in ['', '0.0.0.0', '224.0.0.1', '::1', '192.0.2.31:1234', 'host.invalid', '255.255.255.255']:
            with self.subTest(address=address),self.assertRaises(ValueError):configure_impostor(self.root,address,'32170')
