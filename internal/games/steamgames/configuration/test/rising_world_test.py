"""Reject ambiguous properties and filesystem escapes while retaining owner data."""
import contextlib,io,os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
for path in ['nativeruntime/bounded_file.py','steamgames/configuration/rising-world-unity.py']:exec((ROOT/path).read_text(),namespace)
class RisingConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name);self.config=self.base/'server.properties'
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Rising','MAX_PLAYERS':'8','JOIN_PASSWORD':'','WORLD_NAME':'','WORLD_SEED':'','SERVER_MODE':'pve','TYRAVEX_GAME_HOST_PORT':'32670'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
 def call(self):namespace['configure_rising_world']({},self.base)
 def values(self):return dict(line.split('=',1) for line in self.config.read_text().splitlines() if line and not line.startswith(('#','!')))
 def test_first_start_is_private_idempotent_and_output_only(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.config.read_bytes();self.call();self.assertEqual(first,self.config.read_bytes());self.assertEqual(out.getvalue(),'')
  d=self.values();self.assertEqual(d['Server_Port'],'32670');self.assertEqual(d['World_Name'],'Tyravex');self.assertEqual(d['RCON_Enabled'],'False');self.assertEqual(d['RCON_Password'],'');self.assertEqual(d['Server_Input'],'False');self.assertEqual(self.config.stat().st_mode&0o777,0o600)
 def test_preserves_owner_world_seed_rules_description_and_save(self):
  self.config.write_text('# Owner note\nWorld_Name=Old World\nWorld_Seed=123\nServer_Description=Keep me\nSettings_PeacefulMode=True\nServer_Port=1\n')
  self.call();d=self.values();self.assertEqual(d['World_Name'],'Old World');self.assertEqual(d['World_Seed'],'123');self.assertEqual(d['Server_Description'],'Keep me');self.assertEqual(d['Settings_PeacefulMode'],'True');self.assertIn('# Owner note',self.config.read_text())
  marker=self.base/'Worlds/owner.dat';marker.write_bytes(b'owner');self.call();self.assertEqual(marker.read_bytes(),b'owner')
 def test_explicit_world_seed_pvp_and_secret_remain_properties_only(self):
  with patch.dict(os.environ,{'WORLD_NAME':'My World','WORLD_SEED':'0','SERVER_MODE':'pvp','JOIN_PASSWORD':'isolated-join1234'}):self.call()
  d=self.values();self.assertEqual((d['World_Name'],d['World_Seed'],d['Settings_PvP']),('My World','0','True'));self.assertEqual(d['Server_Password'],'isolated-join1234')
 def test_invalid_environment_never_changes_existing_configuration(self):
  self.call();before=self.config.read_bytes()
  for k,val in [('SERVER_NAME','-flag'),('JOIN_PASSWORD','short'),('WORLD_NAME','../world'),('WORLD_NAME','My World '),('WORLD_NAME',' My World'),('WORLD_SEED','-1'),('WORLD_SEED','2147483648'),('SERVER_MODE','other'),('TYRAVEX_GAME_HOST_PORT','1024'),('MAX_PLAYERS','17')]:
   with patch.dict(os.environ,{k:val}):
    with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_bytes(),before)
 def test_ambiguous_properties_and_controls_fail_without_rewrite(self):
  for raw in ['Server_Port=1\nserver_port=2\n','bad property\n','Server_Name:bad\n','Server_Description=bad\\nname\n','Owner=bad\x00value\n']:
   self.config.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_text(),raw)
 def test_invalid_existing_world_or_seed_is_not_silently_reset(self):
  for raw in ['World_Name=../outside\n','World_Name=/tmp/outside\n','World_Seed=NaN\n','World_Seed=-1\n']:
   self.config.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_text(),raw)
 def test_configuration_symlink_fifo_and_oversize_fail_closed(self):
  outside=self.base/'outside';outside.write_text('keep');self.config.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.config.unlink();os.mkfifo(self.config)
  with self.assertRaises(Exception):self.call()
  self.config.unlink();self.config.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_worlds_symlink_never_writes_outside(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'Worlds').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_selected_world_symlink_is_rejected(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'Worlds').mkdir();(self.base/'Worlds/Tyravex').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_trimmed_world_symlink_cannot_bypass_directory_check(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'Worlds').mkdir();(self.base/'Worlds/My World').symlink_to(outside,target_is_directory=True)
  with patch.dict(os.environ,{'WORLD_NAME':'My World '}):
   with self.assertRaises(Exception):self.call()
  self.assertFalse(self.config.exists());self.assertEqual(list(outside.iterdir()),[])
 def test_native_logs_directory_cannot_escape(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'Logs').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
if __name__=='__main__':unittest.main()
