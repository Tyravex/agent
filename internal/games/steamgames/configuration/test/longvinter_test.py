"""INI restoration, owner preservation and Linux file-boundary regressions."""
import os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/longvinter.py').read_text(),namespace)
class LongvinterConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Longvinter','MAX_PLAYERS':'8','JOIN_PASSWORD':'','SERVER_MODE':'pve','ADMIN_EOS_ID':'','TYRAVEX_GAME_HOST_PORT':'32590'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
  self.directory=self.base/'Longvinter/Saved/Config/LinuxServer';self.directory.mkdir(parents=True)
  self.engine=self.directory/'Engine.ini';self.engine.write_text('[VendorIntegration]\nClientId=isolated-placeholder\nClientSecret=isolated-placeholder-not-real\n')
  self.game=self.directory/'Game.ini';self.private=self.base/'.tyravex-longvinter'
 def call(self):namespace['configure_longvinter']({},self.base)
 def test_restores_native_removed_files_with_private_permissions(self):
  self.call();game=self.game.read_bytes();engine=self.engine.read_bytes()
  self.game.unlink();self.engine.unlink();self.call()
  self.assertEqual(self.game.read_bytes(),game);self.assertEqual(self.engine.read_bytes(),engine)
  for p in [self.game,self.engine,self.directory/'Game.ini.backup',self.private/'Engine.ini.backup']:self.assertEqual(p.stat().st_mode&0o777,0o600)
  self.assertIn(b'RestartTime24h=-1',game);self.assertIn(b'AdminSteamID=\n',game)
 def test_preserves_owner_comments_rules_arrays_and_engine_bytes(self):
  self.game.write_text('; owner comment\n[OwnerRules]\n+Maps=one\n+Maps=two\nRule=keep\n')
  original=self.engine.read_bytes();self.call()
  self.assertIn('; owner comment\n[OwnerRules]\n+Maps=one\n+Maps=two\nRule=keep',self.game.read_text());self.assertEqual(self.engine.read_bytes(),original)
 def test_modes_password_and_owner_identity(self):
  for mode in ['pvp','pve','coop']:
   with patch.dict(os.environ,{'SERVER_MODE':mode,'JOIN_PASSWORD':'IsolatedLongvinter1234','ADMIN_EOS_ID':'A'*32}):self.call()
   t=self.game.read_text();self.assertIn('CoopPlay='+str(mode=='coop').lower(),t);self.assertIn('PVP='+str(mode=='pvp').lower(),t);self.assertIn('AdminSteamID='+'a'*32,t)
 def test_invalid_inputs_fail_before_any_configuration_change(self):
  self.call();original=self.game.read_bytes()
  for k,v in [('SERVER_NAME','bad\nname'),('JOIN_PASSWORD','not-safe-1234'),('SERVER_MODE','bad'),('ADMIN_EOS_ID','1234'),('MAX_PLAYERS','17'),('TYRAVEX_GAME_HOST_PORT','1023')]:
   with patch.dict(os.environ,{k:v}):
    with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.game.read_bytes(),original)
 def test_duplicate_and_misplaced_managed_keys_are_rejected(self):
  section='[/Game/Blueprints/Server/GI_AdvancedSessions.GI_AdvancedSessions_C]\n'
  for t in [section+'Password=x\npassword=y\n',section+section.lower(),'[Other]\nPassword=x\n','[broken\nx=1\n','[Other]\nvalue=\x00\n']:
   self.game.write_text(t)
   with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.game.read_text(),t)
 def test_special_primary_file_is_rejected(self):
  outside=self.base/'outside';outside.write_text('keep');self.game.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.game.unlink();os.mkfifo(self.game)
  with self.assertRaises(Exception):self.call()
 def test_oversized_backup_and_directory_links_fail_closed(self):
  backup=self.directory/'Game.ini.backup';backup.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
  backup.unlink();self.private.rename(self.base/'original-private');outside=self.base/'outside';outside.mkdir();self.private.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_missing_native_engine_fails_without_invented_credentials(self):
  self.engine.unlink()
  with self.assertRaises(ValueError):self.call()
  self.assertFalse(self.game.exists())
if __name__=='__main__':unittest.main()
