"""Exercise headerless settings, private native temp files and unsafe filesystem boundaries."""
import os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
namespace={};root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('project-zomboid.py').read_text(encoding='utf-8'),namespace)
class ProjectZomboidConfiguration(unittest.TestCase):
 def setUp(self):
  tmp=tempfile.TemporaryDirectory();self.addCleanup(tmp.cleanup);self.root=Path(tmp.name);(self.root/'data/Server').mkdir(parents=True);self.path=self.root/'data/Server/Tyravex.ini'
 def configure(self,**changes):
  env=dict(TYRAVEX_GAME_HOST_PORT='32460',WORLD_NAME='Tyravex',ADMIN_PASSWORD='isolated-dummy-password',MAX_PLAYERS='8',PUBLIC='false',PAUSE_WHEN_EMPTY='true');env.update(changes)
  with patch.dict(os.environ,env):namespace['configure_project_zomboid']({},self.root)
 def test_allocation_and_private_controls_override_owner_edits_without_losing_settings(self):
  self.path.write_bytes(b'# owner comment\r\nDefaultPort=1\r\nUDPPort=2\r\nPublicName=Owner game\r\nPassword=owner-secret\r\nRCONPassword=bad\r\nUPnP=true\r\n')
  self.configure();raw=self.path.read_bytes()
  for value in [b'DefaultPort=32460\n',b'UDPPort=32461\n',b'PublicName=Owner game',b'Password=owner-secret',b'UPnP=false',b'RCONPassword=\n',b'RCONPort=0',b'MaxPlayers=8']:self.assertIn(value,raw)
  self.assertEqual(stat.S_IMODE(self.path.stat().st_mode),0o600);self.configure();self.assertEqual(raw,self.path.read_bytes());self.assertTrue((self.root/'data/native-tmp/.tyravex-owned').is_file())
 def test_malformed_duplicate_and_oversized_data_remains_unchanged(self):
  for raw in [b'\xff',b'x'*131073,b'DefaultPort=1\ndefaultport=2\n',b'[Header]\nPort=1\n',b'Port\r=1',b'Name=a\x00b',b'Name=a\xe2\x80\xa8b']:
   self.path.write_bytes(raw)
   with self.subTest(raw=raw[:30]),self.assertRaises((ValueError,UnicodeError,OSError)):self.configure()
   self.assertEqual(self.path.read_bytes(),raw)
 def test_paths_credentials_ports_and_limits_are_bounded(self):
  for values in [dict(WORLD_NAME='../world'),dict(ADMIN_PASSWORD='short'),dict(ADMIN_PASSWORD='password\nBAD=x'),dict(MAX_PLAYERS='33'),dict(TYRAVEX_GAME_HOST_PORT='65535'),dict(PUBLIC='1')]:
   with self.assertRaises(ValueError):self.configure(**values)
   self.assertFalse(self.path.exists())
 def test_links_and_fifos_do_not_escape_or_block(self):
  outside=self.root/'outside';outside.write_bytes(b'owner file');self.path.symlink_to(outside)
  with self.assertRaises((OSError,ValueError)):self.configure()
  self.assertEqual(outside.read_bytes(),b'owner file');self.path.unlink();os.mkfifo(self.path)
  with self.assertRaises((OSError,ValueError)):self.configure()
if __name__=='__main__':unittest.main()
