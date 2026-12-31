"""Verify native JSON allocation, vendor password-file interoperability and path boundaries."""
import hashlib
import json
import os
from pathlib import Path
import stat
import tempfile
import unittest

namespace = {}
module = Path(__file__).resolve().parents[2]
exec((module/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'), namespace)
exec(Path(__file__).with_name('rimworld-together.py').read_text(encoding='utf-8'), namespace)


class RimWorldTogetherConfiguration(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.base = Path(temporary.name)/'project'
        self.base.mkdir()
        self.target = self.base/'Configs/ServerConfig.json'
        self.values = dict(SERVER_NAME='Tyravex Together', MAX_PLAYERS='8', JOIN_PASSWORD='isolated-dummy-rwt-password')

    def configure(self):
        namespace['configure_rimworld_together'](self.base, self.base, self.values, '32475')

    def test_owner_values_persist_and_managed_policy_wins(self):
        self.target.parent.mkdir()
        self.target.write_text(json.dumps(dict(Port=1, IP='1.2.3.4', UseUPnP=True, EnableServerBrowser=True,
            Description='owner description', DisplayChatInConsole=True)), encoding='utf-8')
        self.configure()
        config = json.loads(self.target.read_bytes())
        self.assertEqual(config['Port'], 32475)
        self.assertEqual(config['IP'], '0.0.0.0')
        self.assertFalse(config['UseUPnP'])
        self.assertFalse(config['EnableServerBrowser'])
        self.assertFalse(config['EnableServerTelemetry'])
        self.assertEqual(config['Description'], 'owner description')
        self.assertTrue(config['DisplayChatInConsole'])
        self.assertEqual(config['MaxPlayers'], 8)
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode), 0o600)
        first = self.target.read_bytes()
        self.configure()
        self.assertEqual(first, self.target.read_bytes())
        self.assertFalse(json.loads((self.base/'Configs/Actions/Market.json').read_bytes())['UseGlobalServer'])

    def test_password_matches_observed_vendor_format_and_is_private(self):
        self.configure()
        path = self.base/'Configs/PasswordConfig.bin'
        config = json.loads(path.read_bytes())
        # Captured from setpassword on the pinned release using this disposable password.
        self.assertEqual(config['File']['HashedPassword'], 'D3E01210B076F4AB94229D26F516F5077CBCBC231ACC9F15C5F95A63BE23A858')
        self.assertNotIn(self.values['JOIN_PASSWORD'].encode(), path.read_bytes())
        self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
        self.values['JOIN_PASSWORD'] = 'another-disposable-password'
        self.configure()
        self.assertEqual(json.loads(path.read_bytes())['File']['HashedPassword'], hashlib.sha256(self.values['JOIN_PASSWORD'].encode()).hexdigest().upper())
        bundle = self.base.parent/'.native-rimworld-together/bundle'
        self.assertEqual(os.environ['DOTNET_BUNDLE_EXTRACT_BASE_DIR'], str(bundle))
        self.assertEqual(stat.S_IMODE(bundle.stat().st_mode), 0o700)

    def test_invalid_or_ambiguous_owner_json_is_retained(self):
        self.target.parent.mkdir()
        for raw in [b'[]', b'{"Port":1,"port":2}', b'{"x":NaN}', b'null', b'\xff', b'x'*131073]:
            self.target.write_bytes(raw)
            with self.assertRaises((ValueError, UnicodeError, OSError)):
                self.configure()
            self.assertEqual(self.target.read_bytes(), raw)

    def test_files_and_parent_links_cannot_escape_or_block(self):
        outside = self.base.parent/'outside'
        outside.write_bytes(b'owner file')
        self.target.parent.mkdir()
        self.target.symlink_to(outside)
        with self.assertRaises((ValueError, OSError)):
            self.configure()
        self.assertEqual(outside.read_bytes(), b'owner file')
        self.target.unlink()
        os.mkfifo(self.target)
        with self.assertRaises((ValueError, OSError)):
            self.configure()
        self.target.unlink()
        (self.target.parent/'PasswordConfig.bin').unlink()
        self.target.parent.rmdir()
        self.target.parent.symlink_to(self.base.parent, target_is_directory=True)
        with self.assertRaises((ValueError, OSError)):
            self.configure()
        self.assertFalse((self.base.parent/'PasswordConfig.bin').exists())


if __name__ == '__main__':
    unittest.main()
