"""Exercise the actual private Unreal INI transforms on native Linux."""
import configparser,io,json,os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
namespace=dict(configparser=configparser,io=io)
root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('bounded_ini.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('insurgency-sandstorm.py').read_text(encoding='utf-8'),namespace)
class SandstormConfiguration(unittest.TestCase):
 def setUp(self):
  temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup);self.base=Path(temporary.name)/'project';self.base.mkdir();self.directory=self.base/'Insurgency/Saved/Config/LinuxServer';self.directory.mkdir(parents=True);self.target=self.directory/'Game.ini'
 def configure(self,**changes):
  values=dict(SERVER_NAME='Tyravex Sandstorm',TYRAVEX_GAME_HOST_PORT='32510',MAX_PLAYERS='8');values.update(changes)
  with patch.dict(os.environ,values):namespace['configure_sandstorm']({},self.base)
 def test_owner_gameplay_survives_and_management_stays_private(self):
  self.target.write_text('[Owner]\nRule=keep-me\n[Rcon]\nbEnabled=True\nPassword=owner-secret\nListenPort=1234\n')
  self.configure();p=configparser.ConfigParser();p.read(self.target);self.assertEqual(p['Owner']['Rule'],'keep-me');self.assertEqual(p['Rcon']['bEnabled'],'False');self.assertNotIn('password',p['Rcon']);self.assertNotIn('listenport',p['Rcon']);self.assertEqual(p['/Script/Insurgency.INSGameMode']['ServerHostname'],'Tyravex Sandstorm');self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
  e=configparser.ConfigParser();e.read(self.directory/'Engine.ini');self.assertEqual(e['Core.Log']['LogPros'],'off');self.assertEqual(e['OnlineSubsystem']['bHasVoiceEnabled'],'False');self.assertEqual(e['URL']['Port'],'32510');self.assertEqual(e['OnlineSubsystemSteam']['GameServerQueryPort'],'32511');self.configure();self.assertEqual(p['Owner']['Rule'],'keep-me')
 def test_duplicate_unreal_arrays_and_malformed_input_are_not_silently_lost(self):
  for raw in [b'\xff',b'x'*131073,b'[Owner]\nx=1\nx=2\n',b'[Owner]\nx=1\n[owner]\nx=2\n',b'[DEFAULT]\nx=1\n',b'[Owner]\n+Rules=one\n+Rules=two\n']:
   self.target.write_bytes(raw)
   with self.subTest(raw=raw[:40]),self.assertRaises((ValueError,UnicodeError,OSError,configparser.Error)):self.configure()
   self.assertEqual(self.target.read_bytes(),raw)
 def test_links_fifos_and_parent_escape_are_rejected(self):
  outside=self.base.parent/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
  with self.assertRaises((ValueError,OSError)):self.configure()
  self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
  with self.assertRaises((ValueError,OSError)):self.configure()
  self.target.unlink();self.directory.rmdir();self.directory.symlink_to(self.base,target_is_directory=True)
  with self.assertRaises((ValueError,OSError)):self.configure()
 def test_invalid_names_allocation_and_slots_are_rejected(self):
  for values in [dict(SERVER_NAME=' '),dict(SERVER_NAME='x\x1by'),dict(SERVER_NAME='x\u2028y'),dict(SERVER_NAME='x'*65),dict(TYRAVEX_GAME_HOST_PORT='65535'),dict(TYRAVEX_GAME_HOST_PORT='1'),dict(MAX_PLAYERS='9'),dict(MAX_PLAYERS='0')]:
   with self.subTest(values=values),self.assertRaises(ValueError):self.configure(**values)
if __name__=='__main__':unittest.main()
