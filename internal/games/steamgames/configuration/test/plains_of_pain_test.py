"""Reject ambiguous settings and filesystem escapes without replacing owner worlds."""
import contextlib,io,json,os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
for path in ['nativeruntime/bounded_file.py','steamgames/configuration/plains-of-pain.py']:exec((ROOT/path).read_text(),namespace)
class PlainsConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name);self.directory=self.base/'configs';self.directory.mkdir();self.config=self.directory/'tyravex.json'
  self.env=patch.dict(os.environ,{'SERVER_NAME':'Test Plains','MAX_PLAYERS':'8','JOIN_PASSWORD':'','WORLD_ID':'','WORLD_SEED':'','WORLD_SIZE':'','DIFFICULTY':'1','TYRAVEX_GAME_HOST_PORT':'32650'},clear=False);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
 def call(self):namespace['configure_plains_of_pain']({},self.base)
 def test_first_start_creates_private_data_before_native_logging(self):
  out=io.StringIO()
  with contextlib.redirect_stdout(out):self.call()
  first=self.config.read_bytes();self.call();self.assertEqual(first,self.config.read_bytes());self.assertEqual(out.getvalue(),'')
  data=json.loads(first);self.assertEqual(data['mapId'],1024);self.assertEqual(data['worldSize'],11);self.assertEqual(data['ttr'],0);self.assertEqual((data['port'],data['queryPort']),(32650,32651));self.assertEqual(self.config.stat().st_mode&0o777,0o600);self.assertTrue((self.base/'data/tyravex/main').is_dir())
 def test_preserves_owner_world_seed_size_custom_fields_and_files(self):
  self.config.write_text(json.dumps({'worldId':5,'seed':123,'worldSize':21,'owner':{'note':'keep'},'userdir':'data/owner','namespace':'saved','port':1,'queryPort':2,'ttr':1}))
  self.call();d=json.loads(self.config.read_bytes());self.assertEqual((d['worldId'],d['seed'],d['worldSize']),(5,123,21));self.assertEqual(d['owner'],{'note':'keep'});self.assertEqual((d['port'],d['queryPort'],d['ttr']),(32650,32651,0));self.assertTrue((self.base/'data/owner/saved').is_dir())
  marker=self.base/'data/owner/saved/owner.dat';marker.write_bytes(b'owner');self.call();self.assertEqual(marker.read_bytes(),b'owner')
 def test_explicit_world_and_password_are_private_json_only(self):
  with patch.dict(os.environ,{'WORLD_ID':'7','WORLD_SEED':'0','WORLD_SIZE':'31','DIFFICULTY':'4','JOIN_PASSWORD':'isolated-join1234'}):self.call()
  d=json.loads(self.config.read_bytes());self.assertEqual((d['worldId'],d['seed'],d['worldSize'],d['difficulty']),(7,0,31,4));self.assertEqual(d['password'],'isolated-join1234')
 def test_invalid_environment_never_changes_existing_configuration(self):
  self.call();before=self.config.read_bytes()
  for k,val in [('SERVER_NAME','-flag'),('JOIN_PASSWORD','short'),('WORLD_ID','0'),('WORLD_SEED','-1'),('WORLD_ID','2147483648'),('WORLD_SIZE','12'),('DIFFICULTY','5'),('TYRAVEX_GAME_HOST_PORT','65535'),('MAX_PLAYERS','17')]:
   with patch.dict(os.environ,{k:val}):
    with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_bytes(),before)
 def test_rejects_casefold_duplicates_nonfinite_and_nonobject_json(self):
  for raw in ['{"port":1,"Port":2}','{"Port":1}','{"owner":{"x":1,"X":2}}','{"x":NaN}','{"x":Infinity}','[]','null','{"$bad":1}','{"x\\u0000":1}']:
   self.config.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_text(),raw)
 def test_rejects_invalid_owner_world_without_silent_migration(self):
  for value in [{'mapId':768},{'mapId':True},{'worldId':True},{'worldId':'5'},{'seed':-1},{'worldSize':12}]:
   raw=json.dumps(value);self.config.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_text(),raw)
 def test_relative_data_paths_cannot_escape(self):
  for value in [{'userdir':'../outside'},{'userdir':'/tmp/outside'},{'userdir':'data//x'},{'userdir':'data\\outside'},{'namespace':'../outside'}]:
   raw=json.dumps(value);self.config.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.config.read_text(),raw)
 def test_configuration_symlink_fifo_and_oversize_fail_closed(self):
  outside=self.base/'outside';outside.write_text('keep');self.config.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.config.unlink();os.mkfifo(self.config)
  with self.assertRaises(Exception):self.call()
  self.config.unlink();self.config.write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_data_directory_symlink_never_writes_outside(self):
  outside=self.base/'outside';outside.mkdir();(self.base/'data').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[]);self.assertFalse(self.config.exists())
 def test_configuration_directory_symlink_never_writes_outside(self):
  self.directory.rmdir();outside=self.base/'outside';outside.mkdir();self.directory.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
if __name__=='__main__':unittest.main()
