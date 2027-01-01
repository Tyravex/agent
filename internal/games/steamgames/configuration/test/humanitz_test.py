"""Retain owner world data while rejecting untrusted native INI and filesystem inputs."""
import contextlib,io,os,re,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
for path in ['nativeruntime/bounded_file.py','steamgames/configuration/unreal_ini.py','steamgames/configuration/humanitz.py']:exec((ROOT/path).read_text(),namespace)
class HumanitzConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name);self.directory=self.base/'HumanitZServer';self.directory.mkdir();self.game=self.directory/'GameServerSettings.ini';self.reference=self.directory/'REF_GameServerSettings.ini'
  self.reference.write_text('; vendor reference\n[Host Settings]\nServerName="Default"\nPassword=""\nAdminPass=""\nSaveName="DedicatedSaveMP"\nMaxPlayers=16\nRCONEnabled=false\nSearchID="HumanitZ_Dedicated"\n[World Settings]\nVersion=39\nPVP=true\nVoip=true\nSaveIntervalSec=300\nXpMultiplier=1\n')
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test HumanitZ','MAX_PLAYERS':'8','JOIN_PASSWORD':'','ADMIN_PASSWORD':'','SAVE_NAME':'','SERVER_MODE':'pve','MAX_TICK_RATE':'30','TYRAVEX_GAME_HOST_PORT':'32630'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
 def call(self):namespace['configure_humanitz']({},self.base)
 def test_reference_seed_private_random_password_stability_and_no_output(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.game.read_bytes();self.call();self.assertEqual(first,self.game.read_bytes());self.assertEqual(out.getvalue(),'');self.assertIn('Version=39',self.game.read_text());self.assertIn('SearchID="HumanitZ_Dedicated"',self.game.read_text());self.assertEqual(self.game.stat().st_mode&0o777,0o600)
  self.assertGreaterEqual(len(re.search(r'^AdminPass="([^"]+)"',self.game.read_text(),re.M)[1]),32)
 def test_owner_world_comments_settings_and_password_are_retained(self):
  self.game.write_text('; owner comment\n[Host Settings]\nSaveName="Owner_World"\nAdminPass="owner-password1234"\nSearchID="OwnerSearch"\n[World Settings]\nXpMultiplier=2\nSaveIntervalSec=60\n[OwnerRules]\n+Rule=one\n+Rule=two\n');self.call();t=self.game.read_text()
  for x in ['; owner comment','SaveName="Owner_World"','AdminPass="owner-password1234"','SearchID="OwnerSearch"','XpMultiplier=2','SaveIntervalSec=60','+Rule=one\n+Rule=two']:self.assertIn(x,t)
 def test_explicit_world_mode_password_and_actual_tick_settings(self):
  with patch.dict(os.environ,{'SAVE_NAME':'Chosen_World','SERVER_MODE':'pvp','JOIN_PASSWORD':'isolated-join1234','ADMIN_PASSWORD':'isolated-admin1234'}):self.call()
  t=self.game.read_text()
  for x in ['SaveName="Chosen_World"','Password="isolated-join1234"','AdminPass="isolated-admin1234"','PVP=true','Voip=false','RCONEnabled=false']:self.assertIn(x,t)
  self.assertIn('t.MaxFPS=30',(self.directory/'Saved/Config/LinuxServer/Engine.ini').read_text())
 def test_invalid_scalars_fail_without_mutation(self):
  self.call();before=self.game.read_bytes()
  for key,val in [('SERVER_NAME','-flags'),('SAVE_NAME','../world'),('SERVER_MODE','invalid'),('JOIN_PASSWORD','bad=secret12345'),('ADMIN_PASSWORD','short'),('MAX_PLAYERS','17'),('MAX_TICK_RATE','61'),('TYRAVEX_GAME_HOST_PORT','65535')]:
   with patch.dict(os.environ,{key:val}):
    with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.game.read_bytes(),before)
 def test_ambiguous_headers_fields_and_controls_fail_closed(self):
  for t in ['[Host Settings]\nMaxPlayers=1\nmaxplayers=2\n','[Host Settings]\n+MaxPlayers=2\n','[Other]\nSaveName="escape"\n','[Host Settings]\n[host settings]\n','[broken\nx=1\n','[Other]\nx=\x00\n']:
   self.game.write_text(t)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(t,self.game.read_text())
 def test_target_symlink_fifo_and_oversize_never_escape(self):
  outside=self.base/'outside';outside.write_text('keep');self.game.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.game.unlink();os.mkfifo(self.game)
  with self.assertRaises(Exception):self.call()
  self.game.unlink();self.game.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_reference_symlink_fifo_and_oversize_fail_closed(self):
  outside=self.base/'outside';outside.write_text('keep');self.reference.unlink();self.reference.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.reference.unlink();os.mkfifo(self.reference)
  with self.assertRaises(Exception):self.call()
  self.reference.unlink();self.reference.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
  self.assertFalse(self.game.exists());self.assertEqual(outside.read_text(),'keep')
 def test_directory_symlink_never_writes_outside(self):
  self.reference.unlink();self.directory.rmdir();outside=self.base/'outside-dir';outside.mkdir();self.directory.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
if __name__=='__main__':unittest.main()
