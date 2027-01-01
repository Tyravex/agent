"""Linux boundaries for private Nuclear Option configuration and persistent owner settings."""
import json,os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/nuclear-option.py').read_text(),namespace)
class NuclearOptionConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Nuclear','MAX_PLAYERS':'8','FPS_LIMIT':'30','JOIN_PASSWORD':'','ADVERTISE_ONLINE':'false','TYRAVEX_GAME_HOST_PORT':'32580'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous));self.path=self.base/'DedicatedServerConfig.json'
 def call(self):namespace['configure_nuclear_option']({},self.base)
 def data(self):return json.loads(self.path.read_bytes())
 def test_private_defaults_and_authoritative_port_repair(self):
  self.call();d=self.data();self.assertEqual(d['Port'],{'IsOverride':True,'Value':32580});self.assertEqual(d['QueryPort'],{'IsOverride':True,'Value':32581});self.assertTrue(d['Hidden'])
  self.assertEqual(self.path.stat().st_mode&0o777,0o600);self.assertEqual(len(d['MissionRotation']),3);self.assertFalse(d['IdleBypass']);self.assertFalse(d['EnableTacviewRecording'])
  d['Port']['Value']=1;d['QueryPort']['Value']=2;self.path.write_text(json.dumps(d));self.call();self.assertEqual(self.data()['Port']['Value'],32580)
 def test_preserves_owner_rotation_staff_timing_and_files(self):
  self.call();d=self.data();d.update(NoPlayerStopTime=77,MissionRotation=[{'Key':{'Group':'BuiltIn','Name':'Cold Front'},'MaxTime':1800}],StaffListPaths=['owner-staff.json'],OwnerNote='keep');self.path.write_text(json.dumps(d))
  note=self.base/'missions/owner.json';note.write_text('keep');self.call();result=self.data()
  for key in ['NoPlayerStopTime','MissionRotation','StaffListPaths','OwnerNote']:self.assertEqual(result[key],d[key])
  self.assertEqual(note.read_text(),'keep')
 def test_explicit_private_password_and_public_choice(self):
  os.environ.update(JOIN_PASSWORD='isolated-nuclear-1234',ADVERTISE_ONLINE='true');self.call();self.assertEqual(self.data()['Password'],'isolated-nuclear-1234');self.assertFalse(self.data()['Hidden'])
 def test_invalid_inputs_and_ports_fail_without_rewrite(self):
  self.call();original=self.path.read_bytes()
  for key,value in [('SERVER_NAME','bad\nname'),('JOIN_PASSWORD','short'),('FPS_LIMIT','61'),('MAX_PLAYERS','17'),('ADVERTISE_ONLINE','yes'),('TYRAVEX_GAME_HOST_PORT','65535'),('TYRAVEX_GAME_HOST_PORT','1023')]:
   with patch.dict(os.environ,{key:value}):
    with self.assertRaises(ValueError):self.call()
   self.assertEqual(self.path.read_bytes(),original)
 def test_duplicate_json_and_nonfinite_data_fail_closed(self):
  for raw in [b'{"Port":{},"port":{}}',b'{"nested":{"X":1,"x":2}}',b'{"other":NaN}',b'[]',b'not-json']:
   self.path.write_bytes(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.path.read_bytes(),raw)
 def test_symlink_fifo_and_oversized_config_fail_closed(self):
  outside=self.base/'outside';outside.write_text('keep');self.path.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.path.unlink();os.mkfifo(self.path)
  with self.assertRaises(Exception):self.call()
  self.path.unlink();self.path.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_symlink_mission_directory_is_rejected(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'missions').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
if __name__=='__main__':unittest.main()
