"""Exercise actual descriptor boundaries while substituting only application execution."""
from pathlib import Path
import os
import tempfile
import unittest
from unittest.mock import patch
import launch

@unittest.skipUnless(os.name=='posix','Requires real Linux descriptor semantics')
class LaunchTests(unittest.TestCase):
    def setUp(self):
        self.temporary=tempfile.TemporaryDirectory();self.addCleanup(self.temporary.cleanup)
        self.root=Path(self.temporary.name);self.app=self.root/'app';self.app.mkdir()
        self.project=self.app/'project';self.project.mkdir()
    def run_launcher(self):
        with patch.object(launch,'Path',lambda _:self.project),patch.object(launch.os,'chdir') as chdir,patch.dict(os.environ,{'TYRAVEX_GAME_HOST_PORT':'37948'},clear=True),patch.object(launch,'supervise_application',return_value=0) as application:
            with self.assertRaises(SystemExit) as result:launch.main()
            self.assertEqual(result.exception.code,0)
            application.assert_called_once()
            self.assertEqual(application.call_args.args[0],'/opt/tyravex/dotnet/dotnet')
            self.assertEqual(application.call_args.kwargs['stop_command'],b'shutdown')
    def test_fresh_private_state_and_managed_settings(self):
        self.run_launcher();private=self.app/'.native-ragecoop'
        self.assertIn(b'<Port>37948</Port>',(private/'server.xml').read_bytes())
        self.assertEqual((private/'server.xml').stat().st_mode&0o777,0o600)
        self.assertEqual((self.project/'Settings.xml').stat().st_mode&0o777,0o600)
    def test_private_state_is_outside_the_owner_project(self):
        self.run_launcher();self.assertFalse((self.project/'.native-ragecoop').exists())
    def test_owner_resources_are_not_copied_into_engine_search_path(self):
        owner=self.project/'Resources/Server/Injected';owner.mkdir(parents=True);(owner/'Injected.dll').write_bytes(b'owner-code-not-loaded')
        self.run_launcher();self.assertFalse((self.app/'.native-ragecoop/state/Resources/Server/Injected').exists())
    def test_symlink_private_state_does_not_modify_target(self):
        outside=self.root/'outside';outside.mkdir();(self.app/'.native-ragecoop').symlink_to(outside,target_is_directory=True)
        with self.assertRaises(OSError):self.run_launcher()
        self.assertEqual(list(outside.iterdir()),[])
    def test_symlink_owner_configuration_does_not_modify_target(self):
        outside=self.root/'outside';outside.write_bytes(b'retained');(self.project/'Settings.xml').symlink_to(outside)
        with self.assertRaises(OSError):self.run_launcher()
        self.assertEqual(outside.read_bytes(),b'retained')
    def test_symlink_private_configuration_does_not_modify_target(self):
        private=self.app/'.native-ragecoop';private.mkdir();outside=self.root/'outside';outside.write_bytes(b'retained');(private/'server.xml').symlink_to(outside)
        with self.assertRaises(OSError):self.run_launcher()
        self.assertEqual(outside.read_bytes(),b'retained')
    def test_fifo_owner_configuration_is_rejected_without_blocking(self):
        os.mkfifo(self.project/'Settings.xml')
        with self.assertRaises(ValueError):self.run_launcher()
    def test_retained_preferences_survive_repeated_configuration(self):
        (self.project/'Settings.xml').write_bytes(b'<Settings><MaxLatency>321</MaxLatency></Settings>')
        self.run_launcher();first=(self.project/'Settings.xml').read_bytes();self.run_launcher()
        self.assertEqual((self.project/'Settings.xml').read_bytes(),first)
        self.assertIn(b'<MaxLatency>321</MaxLatency>',first)

if __name__=='__main__':unittest.main(verbosity=2)
