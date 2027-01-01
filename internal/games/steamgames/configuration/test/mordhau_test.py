"""Private scalar updates must retain owner Unreal arrays and Linux file boundaries."""
import contextlib,io,os,re,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/unreal_ini.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/mordhau.py').read_text(),namespace)
class MordhauConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Mordhau','MAX_PLAYERS':'8','JOIN_PASSWORD':'','ADMIN_PASSWORD':'','STARTUP_MAP':'FFA_ThePit','MAX_TICK_RATE':'30','TYRAVEX_GAME_HOST_PORT':'32610'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
  self.directory=self.base/'Mordhau/Saved/Config/LinuxServer';self.directory.mkdir(parents=True)
  self.game=self.directory/'Game.ini';self.engine=self.directory/'Engine.ini'
 def call(self):namespace['configure_mordhau']({},self.base)
 def test_generated_admin_is_private_stable_and_not_printed(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.game.read_bytes();self.call();self.assertEqual(first,self.game.read_bytes());self.assertEqual(out.getvalue(),'')
  secret=re.search(r'^AdminPassword=(.+)$',self.game.read_text(),re.M)[1];self.assertGreaterEqual(len(secret),32)
  for p in [self.game,self.engine]:self.assertEqual(p.stat().st_mode&0o777,0o600)
 def test_preserves_owner_comments_arrays_rotations_and_unrelated_scalars(self):
  source='; owner comment\n[/Script/Mordhau.MordhauGameMode]\nMapRotation=FFA_ThePit\nMapRotation=TDM_Camp\n+MapRotation=SKM_Grad\nTeamDamageFactor=0.25\n[OwnerRules]\n+Maps=one\n+Maps=two\n'
  self.game.write_text(source);self.engine.write_text('[Owner]\nRule=keep\n');self.call()
  self.assertIn(source,self.game.read_text());self.assertIn('[Owner]\nRule=keep',self.engine.read_text())
 def test_explicit_private_passwords_and_all_stock_maps(self):
  for game_map in ['FFA_ThePit','TDM_Camp','SKM_Grad']:
   with patch.dict(os.environ,{'STARTUP_MAP':game_map,'JOIN_PASSWORD':'isolated-join-1234','ADMIN_PASSWORD':'isolated-admin-1234'}):self.call()
   self.assertIn('ServerPassword=isolated-join-1234',self.game.read_text());self.assertIn('AdminPassword=isolated-admin-1234',self.game.read_text())
 def test_invalid_inputs_fail_before_changes(self):
  self.call();before=self.game.read_bytes()
  for key,value in [('SERVER_NAME','bad\nname'),('JOIN_PASSWORD','bad=secret1234'),('ADMIN_PASSWORD','short'),('STARTUP_MAP','../map'),('MAX_PLAYERS','17'),('MAX_TICK_RATE','19'),('TYRAVEX_GAME_HOST_PORT','65534')]:
   with patch.dict(os.environ,{key:value}):
    with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.game.read_bytes(),before)
 def test_ambiguous_managed_scalars_and_headers_fail_closed(self):
  section='[/Script/Mordhau.MordhauGameSession]\n'
  for text in [section+'MaxSlots=1\nmaxslots=2\n',section+'+MaxSlots=2\n','[Other]\nServerName=bad\n',section+section.lower(),'[broken\nx=1\n','[Other]\nvalue=\x00\n']:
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
  self.game.write_text('[/Script/Mordhau.MordhauGameSession]\nAdminPassword=isolated-owner-1234\n');self.call();self.assertIn('AdminPassword=isolated-owner-1234',self.game.read_text())
if __name__=='__main__':unittest.main()
