import os
from pathlib import Path
import tempfile
import unittest

# Only repository-owned primitives are loaded; game configuration is never executed.
namespace={}
games=Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('beammp.py').read_text(),namespace)


class BeamMPConfigurationTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.base=Path(temporary.name)/'project';self.base.mkdir()
        self.values={'SERVER_NAME':'Test {game}', 'MAX_PLAYERS':'8','MAX_CARS':'2','LAN_ONLY':'true','AUTH_KEY':''}
        self.original=dict(os.environ);self.addCleanup(lambda:(os.environ.clear(),os.environ.update(self.original)))

    def configure(self):namespace['configure_beammp'](self.base,self.base,self.values,'32170')

    def test_private_copy_preserves_owner_settings_and_forces_runtime_allocation(self):
        raw=b'[General]\nPort=9999\nMap="/levels/smallgrid/info.json"\n[Misc]\nUpdateReminderTime="30s"\n'
        source=self.base/'ServerConfig.toml';source.write_bytes(raw)
        self.configure()
        self.assertEqual(source.read_bytes(),raw)
        secret=self.base.parent/'.native-beammp/ServerConfig.toml'
        self.assertEqual(secret.read_bytes(),raw);self.assertEqual(secret.stat().st_mode&0o777,0o600)
        self.assertEqual(os.environ['BEAMMP_PORT'],'32170');self.assertEqual(os.environ['BEAMMP_IP'],'0.0.0.0')
        self.assertEqual(os.environ['BEAMMP_NAME'],'Test {game}')

    def test_public_key_is_not_written_to_owner_configuration(self):
        self.values.update(LAN_ONLY='false',AUTH_KEY='12345678-1234-1234-1234-123456789abc')
        self.configure()
        self.assertNotIn(self.values['AUTH_KEY'],(self.base/'ServerConfig.toml').read_text())
        self.assertEqual(os.environ['BEAMMP_AUTH_KEY'],self.values['AUTH_KEY'])

    def test_public_mode_without_key_or_malformed_key_rejected(self):
        for key in ('','bad\nkey'):
            self.values.update(LAN_ONLY='false',AUTH_KEY=key)
            with self.assertRaises(ValueError):self.configure()

    def test_duplicate_toml_and_symlink_paths_rejected(self):
        source=self.base/'ServerConfig.toml';source.write_text('[General]\nPort=1\nPort=2\n')
        with self.assertRaises(ValueError):self.configure()
        source.unlink();source.symlink_to(self.base.parent/'outside')
        with self.assertRaises(OSError):self.configure()


if __name__=='__main__':unittest.main()
