"""Private scalar updates must retain owner Unreal arrays and Linux file boundaries."""
import contextlib,io,os,re,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/unreal_ini.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/renown_vendor.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/renown.py').read_text(),namespace)
class RenownConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  d=self.base/'.tyravex-renown';d.mkdir();(d/'vendor-auth.json').write_text('{"DedicatedServerClientId":"SyntheticClient123456","DedicatedServerClientSecret":"SyntheticSecret123456"}')
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Renown','MAX_PLAYERS':'8','JOIN_PASSWORD':'','ADMIN_PASSWORD':'','SAVE_NAME':'','MAX_TICK_RATE':'30','TYRAVEX_GAME_HOST_PORT':'32620'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
  self.directory=self.base/'Renown_Combat/Saved/Config/LinuxServer';self.directory.mkdir(parents=True)
  self.game=self.directory/'Game.ini';self.engine=self.directory/'Engine.ini'
 def call(self):namespace['configure_renown']({},self.base)
 def test_generated_admin_is_private_stable_and_not_printed(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.game.read_bytes();self.call();self.assertEqual(first,self.game.read_bytes());self.assertEqual(out.getvalue(),'')
  secret=re.search(r'^AdminPassword=(.+)$',self.game.read_text(),re.M)[1];self.assertGreaterEqual(len(secret),32)
  for p in [self.game,self.engine]:self.assertEqual(p.stat().st_mode&0o777,0o600)
 def test_preserves_owner_comments_arrays_rotations_and_unrelated_scalars(self):
  source='; owner comment\n[OwnerGameplay]\nMapRotation=FFA_ThePit\nMapRotation=TDM_Camp\n+MapRotation=SKM_Grad\nTeamDamageFactor=0.25\n[OwnerRules]\n+Maps=one\n+Maps=two\n'
  self.game.write_text(source);self.engine.write_text('[Owner]\nRule=keep\n');self.call()
  self.assertIn(source,self.game.read_text());self.assertIn('[Owner]\nRule=keep',self.engine.read_text())
 def test_private_passwords_save_selection_and_redpoint_tick(self):
  with patch.dict(os.environ,{'JOIN_PASSWORD':'isolated-join-1234','ADMIN_PASSWORD':'isolated-admin-1234','SAVE_NAME':'Owner_World'}):self.call()
  value=self.game.read_text()
  for field in ['ServerPassword=isolated-join-1234','AdminPassword=isolated-admin-1234','GameSaveName=Owner_World','EnableRCON=False','PrivateSession=True']:self.assertIn(field,value)
  self.assertIn('NetServerMaxTickRate=30',(self.directory/'OnlineSubsystemRedpointEOS.ini').read_text())
  self.assertNotIn('isolated-admin-1234',self.engine.read_text())
  self.assertIn('t.MaxFPS=30',self.engine.read_text())
 def test_existing_world_and_owner_private_selection_are_retained(self):
  self.game.write_text('[/Game/Core/Blueprints/Renown_GameInstance.Renown_GameInstance_C]\nGameSaveName=OldWorld\nPrivateSession=False\nAdminPassword=isolated-owner-1234\n')
  self.call();value=self.game.read_text()
  for field in ['GameSaveName=OldWorld','PrivateSession=False','AdminPassword=isolated-owner-1234']:self.assertIn(field,value)
 def test_missing_vendor_configuration_is_rejected(self):
  (self.base/'.tyravex-renown/vendor-auth.json').unlink()
  with self.assertRaises(Exception):self.call()
  self.assertFalse(self.game.exists())
 def test_invalid_inputs_fail_before_changes(self):
  self.call();before=self.game.read_bytes()
  for key,value in [('SERVER_NAME','bad\nname'),('JOIN_PASSWORD','bad=secret1234'),('ADMIN_PASSWORD','short'),('SAVE_NAME','../map'),('SAVE_NAME','SaveGameMetaData'),('SAVE_NAME','PlayerFactionSaves'),('SAVE_NAME','AdminWhitelist'),('SAVE_NAME','PlayerTokens'),('MAX_PLAYERS','17'),('MAX_TICK_RATE','19'),('TYRAVEX_GAME_HOST_PORT','65535')]:
   with patch.dict(os.environ,{key:value}):
    with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.game.read_bytes(),before)
 def test_ambiguous_managed_scalars_and_headers_fail_closed(self):
  section='[/Game/Core/Blueprints/Renown_GameInstance.Renown_GameInstance_C]\n'
  for text in [section+'MaxPlayers=1\nmaxplayers=2\n',section+'+MaxPlayers=2\n','[Other]\nServerName=bad\n',section+section.lower(),'[broken\nx=1\n','[Other]\nvalue=\x00\n']:
   self.game.write_text(text)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.game.read_text(),text)
 def test_file_symlinks_and_fifo_never_escape_or_block(self):
  outside=self.base/'outside';outside.write_text('keep');self.game.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.game.unlink();os.mkfifo(self.game)
  with self.assertRaises(Exception):self.call()
 def test_oversized_file_and_directory_symlink_are_rejected(self):
  self.game.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
  self.game.unlink();self.directory.rmdir();outside=self.base/'outside-dir';outside.mkdir();self.directory.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_blank_panel_admin_retains_owner_selected_secret(self):
  self.game.write_text('[/Game/Core/Blueprints/Renown_GameInstance.Renown_GameInstance_C]\nAdminPassword=isolated-owner-1234\n');self.call();self.assertIn('AdminPassword=isolated-owner-1234',self.game.read_text())
if __name__=='__main__':unittest.main()
