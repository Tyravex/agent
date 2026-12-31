"""Linux JSON boundaries keep allocations authoritative without replacing owner data."""
import json,os,tempfile,unittest
from pathlib import Path
namespace={};ROOT=Path(__file__).resolve().parents[2]
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('jc3mp.py').read_text(),namespace)
class JC3MPConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.env={'SERVER_NAME':'Test JC3MP','MAX_PLAYERS':'8','JOIN_PASSWORD':'private-test-1234','TYRAVEX_GAME_HOST_PORT':'32560','ADVERTISE_ONLINE':'false','MAX_TICK_RATE':'30'}
  from unittest.mock import patch
  self.patch=patch.dict(os.environ,self.env);self.patch.start();self.addCleanup(self.patch.stop)
  old=os.umask(0o022);self.addCleanup(lambda:os.umask(old))
 def call(self):namespace['configure_jc3mp']({},self.base)
 def test_allocation_password_owner_configuration_and_mode(self):
  p=self.base/'config.json';p.write_text(json.dumps({'port':1,'maxPlayers':100,'description':'Owner description','requiredDLC':[400551],'owner':{'keep':True},'logo':'/private/path'}))
  self.call();d=json.loads(p.read_bytes())
  self.assertEqual((d['port'],d['queryPort'],d['httpPort']),(32560,32561,32563))
  self.assertEqual(d['password'],'private-test-1234');self.assertEqual(d['owner'],{'keep':True});self.assertEqual(d['requiredDLC'],[400551]);self.assertEqual(d['description'],'Owner description');self.assertEqual(d['logo'],'')
  self.assertFalse(d['announce']);self.assertEqual(p.stat().st_mode&0o777,0o600)
 def test_case_duplicates_nonobjects_and_numbers_fail_closed(self):
  p=self.base/'config.json'
  for raw in ['{"port":1,"PORT":2}','[]','{"bad":NaN}']:
   p.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(p.read_text(),raw)
 def test_symlinks_and_special_files_are_rejected(self):
  p=self.base/'config.json';outside=self.base/'private';outside.write_text('keep');p.symlink_to(outside)
  with self.assertRaises(OSError):self.call()
  self.assertEqual(outside.read_text(),'keep');p.unlink();os.mkfifo(p)
  with self.assertRaises(Exception):self.call()
 def test_port_overflow_and_invalid_names_secrets_rates(self):
  for key,value in [('TYRAVEX_GAME_HOST_PORT','65533'),('TYRAVEX_GAME_HOST_PORT','-1'),('SERVER_NAME',' '),('JOIN_PASSWORD','short'),('JOIN_PASSWORD','valid-test-token\nother'),('MAX_TICK_RATE','61'),('MAX_PLAYERS','33'),('ADVERTISE_ONLINE','yes')]:
   old=os.environ[key];os.environ[key]=value
   try:
    with self.assertRaises(ValueError):self.call()
   finally:os.environ[key]=old
if __name__=='__main__':unittest.main()
