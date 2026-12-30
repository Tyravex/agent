from pathlib import Path
import json
import tempfile
import unittest

namespace={}
games=Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('limbo.py').read_text(),namespace)


class LimboConfigurationTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);self.file=self.root/'server.properties'
        self.values={'SERVER_NAME':'Owner "name" \\ test ż','MAX_PLAYERS':'16'}

    def configure(self):namespace['configure_limbo'](self.root,self.values,'32171')

    def test_owner_rules_preserved_and_managed_properties_have_final_precedence(self):
        self.file.write_bytes(b'# owner comment\nserver-port=1\nserver\\u002dport=2\nallow-chat=false\nbungeecord=false\n')
        self.configure();raw=self.file.read_text()
        self.assertIn('# owner comment',raw);self.assertIn('allow-chat=false',raw)
        self.assertIn('server-port=32171',raw);self.assertIn('server-ip=0.0.0.0',raw)
        self.assertIn('log-player-ip-addresses=false',raw)
        # Strip the one Properties escape layer before parsing the application JSON.
        encoded=next(v.split('=',1)[1] for v in raw.splitlines() if v.startswith('motd='))
        self.assertEqual(json.loads(encoded.replace('\\\\','\\'))['text'],self.values['SERVER_NAME'])
        before=self.file.read_bytes();self.configure();self.assertEqual(self.file.read_bytes(),before)

    def test_continuations_controls_oversize_and_link_fail_without_overwrite(self):
        for raw in [b'owner=value\\\nserver-port=1\n',b'owner=bad\x00',b'x'*131073]:
            self.file.write_bytes(raw)
            with self.assertRaises((ValueError,OSError)):self.configure()
            self.assertEqual(self.file.read_bytes(),raw)
        self.file.unlink();target=self.root/'target';target.write_bytes(b'owner')
        self.file.symlink_to(target)
        with self.assertRaises(OSError):self.configure()
        self.assertEqual(target.read_bytes(),b'owner')
