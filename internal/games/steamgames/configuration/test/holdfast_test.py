"""Exercise the filesystem and parser boundary before native server execution."""
import contextlib,io,os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
for path in [ROOT/'nativeruntime/bounded_file.py',ROOT/'steamgames/configuration/holdfast-naw.py']:exec(path.read_text(),namespace)
class HoldfastConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name);self.file=self.base/'configs/tyravex-nations.txt'
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Holdfast','MAX_PLAYERS':'8','JOIN_PASSWORD':'','ADMIN_PASSWORD':'','SERVER_REGION':'europe','TYRAVEX_GAME_HOST_PORT':'32680'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  old=os.umask(0o022);self.addCleanup(lambda:os.umask(old))
 def call(self,profile='nations'):namespace['configure_holdfast']({'selectedProfile':profile},self.base)
 def seed(self,text):self.file.parent.mkdir(exist_ok=True);self.file.write_text(text)
 def test_fresh_private_idempotent_admin_and_no_logging(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.file.read_bytes();self.call();self.assertEqual(first,self.file.read_bytes());self.assertEqual(out.getvalue(),'');self.assertEqual(self.file.stat().st_mode&0o777,0o600)
  text=first.decode();self.assertRegex(text,r'server_admin_password [a-f0-9]{48}\n');self.assertIn('steam_query_port 32681',text);self.assertNotIn('server_password ',text)
 def test_profile_files_are_independent_and_preserve_both_rotations(self):
  self.call();first=self.file.read_bytes();self.call('frontlines');other=self.base/'configs/tyravex-frontlines.txt';front=other.read_bytes();self.assertIn(b'frontlines_mode true',front);self.assertIn(b'map_name countryside',front);self.assertEqual(first,self.file.read_bytes());self.call();self.assertEqual(front,other.read_bytes())
 def test_owner_rotations_comments_and_rules_are_retained_with_pinned_limits(self):
  self.seed('# Owner note\nserver_name Old\nserver_port 1\nsteam_query_port 2\nserver_admin_password owner-private12345\n!map_rotation start\nmap_name SnowyPlains\nmaximum_players 150\nfriendly_fire true\n!map_rotation end\n!map_rotation start\nmap_name PalisadeArena\n!map_rotation end\n')
  self.call();text=self.file.read_text();self.assertIn('# Owner note',text);self.assertIn('map_name SnowyPlains',text);self.assertIn('friendly_fire true',text);self.assertIn('server_admin_password owner-private12345',text);self.assertEqual(text.count('maximum_players 8'),3);self.assertNotIn('maximum_players 150',text);self.assertIn('server_port 32680',text)
 def test_private_explicit_passwords_and_regions(self):
  with patch.dict(os.environ,{'JOIN_PASSWORD':'isolated-join12345','ADMIN_PASSWORD':'isolated-admin12345','SERVER_REGION':'japan'}):self.call()
  text=self.file.read_text();self.assertIn('server_password isolated-join12345',text);self.assertIn('server_admin_password isolated-admin12345',text);self.assertIn('server_region japan',text)
 def test_invalid_inputs_never_rewrite_configuration(self):
  self.call();before=self.file.read_bytes()
  for key,val in [('SERVER_NAME','Name '),('SERVER_NAME','-flag'),('JOIN_PASSWORD','short'),('JOIN_PASSWORD','bad=secret12345'),('ADMIN_PASSWORD','bad\nname123456'),('MAX_PLAYERS','17'),('MAX_PLAYERS','0'),('SERVER_REGION','../../outside'),('TYRAVEX_GAME_HOST_PORT','65535')]:
   with patch.dict(os.environ,{key:val}):
    with self.assertRaises(Exception):self.call()
   self.assertEqual(self.file.read_bytes(),before)
 def test_highest_primary_port_has_bounded_auxiliary_ports(self):
  with patch.dict(os.environ,{'TYRAVEX_GAME_HOST_PORT':'65534'}):self.call()
  self.assertIn('steam_query_port 65535',self.file.read_text())
 def test_unknown_profile_cannot_select_an_arbitrary_path(self):
  for profile in ['../outside','nations/../other','', 'unknown']:
   if profile=='':continue
   with self.assertRaises(Exception):self.call(profile)
  self.assertFalse(self.file.exists())
 def test_ambiguous_globals_and_malformed_rotations_fail_without_rewrite(self):
  for text in ['server_port 1\nSERVER_PORT 2\n','!map_rotation start\nserver_port 1\n!map_rotation end\n','!map_rotation end\n','!map_rotation start\n!map_rotation start\n','!map_rotation start\nmap_name X\n','owner\x00bad value\n','owner missing-rotation\n']:
   self.seed(text)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.file.read_text(),text)
 def test_imports_cannot_reintroduce_owner_ports(self):
  for text in ['import ../other.txt\n','!map_rotation start\nimport other.txt\n!map_rotation end\n']:
   self.seed(text)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.file.read_text(),text)
 def test_duplicate_rotation_limits_fail_closed(self):
  self.seed('!map_rotation start\nmaximum_players 8\nmaximum_players 200\n!map_rotation end\n')
  with self.assertRaises(Exception):self.call()
 def test_scheduler_stays_owned_by_the_panel(self):
  self.seed('server_autoshutdown_interval_minutes 1\nserver_autorestart_interval_minutes 1\n!map_rotation start\nmap_name PalisadeArena\n!map_rotation end\n');self.call();self.assertNotIn('server_autoshutdown',self.file.read_text());self.assertNotIn('server_autorestart',self.file.read_text())
 def test_configuration_symlink_fifo_and_oversize_are_rejected(self):
  self.file.parent.mkdir();outside=self.base/'outside';outside.write_text('keep');self.file.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.file.unlink();os.mkfifo(self.file)
  with self.assertRaises(Exception):self.call()
  self.file.unlink();self.file.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_state_and_log_paths_never_follow_links_or_fifos(self):
  outside=self.base/'outside';outside.write_text('keep');(self.base/'state').mkdir();target=self.base/'state/bannedplayers.txt';target.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');target.unlink();os.mkfifo(target)
  with self.assertRaises(Exception):self.call()
 def test_configuration_directory_cannot_escape(self):
  outside=self.base/'outside';outside.mkdir();self.file.parent.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
if __name__=='__main__':unittest.main()
