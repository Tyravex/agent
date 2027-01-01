"""Linux boundaries for LAC allocation, private credentials and owner-state preservation."""
import os,re,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'nativearchive/configuration/lac-online.py').read_text(),namespace)
class LACOnlineConfiguration(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.values={'STARTUP_MAP':'TrainFacility','MAX_PLAYERS':'8','ADMIN_CODE':'','JOIN_PASSWORD':'','RP_USERNAME':'HOST','RP_PASSWORD':'','ADVERTISE_ONLINE':'false'}
  from unittest.mock import patch
  self.environment=patch.dict(os.environ,{},clear=False);self.environment.start();self.addCleanup(self.environment.stop)
  old=os.umask(0o022);self.addCleanup(lambda:os.umask(old))
  self.path=self.base/'.config/unity3d/MA/LAC/ServerConfig.txt'
 def call(self,port='32570'):namespace['configure_lac_online'](self.base,self.values,port)
 def entries(self):return {line.split('=',1)[0].strip().lower():line.split('=',1)[1].strip() for line in self.path.read_text().splitlines() if '=' in line}
 def test_private_defaults_are_persistent_and_port_authoritative(self):
  self.call();first=self.entries();self.assertRegex(first['admin code'],r'^[0-9]{16}$');self.assertRegex(first['password'],r'^[0-9a-f]{48}$')
  self.assertEqual(first['starting port'],'32570');self.assertEqual(first['share to community'],'false');self.assertEqual(first['lock down'],'true');self.assertEqual(first['restart timer'],'never');self.assertEqual(first['anti-cheat'],'enabled')
  self.assertEqual(self.path.stat().st_mode&0o777,0o600);self.assertEqual(os.environ['HOME'],str(self.base))
  self.call();self.assertEqual(self.entries(),first)
 def test_preserves_owner_comments_unknown_fields_and_private_preferences(self):
  self.call();data=self.path.read_text()+'\\n(Owner)\\ncustom setting=keep\\n# Owner comment\\n';self.path.write_text(data.replace('\\n','\n'))
  prefs=self.path.with_name('prefs');prefs.write_bytes(b'owner prefs');self.call()
  self.assertIn('custom setting=keep',self.path.read_text());self.assertIn('# Owner comment',self.path.read_text());self.assertEqual(prefs.read_bytes(),b'owner prefs')
 def test_explicit_credentials_and_allocation_replace_owner_managed_values(self):
  self.call();self.values.update(ADMIN_CODE='1234567890123456',JOIN_PASSWORD='private-join-1234',RP_PASSWORD='private-roleplay-5678',STARTUP_MAP='City')
  self.call('32580');d=self.entries();self.assertEqual(d['starting port'],'32580');self.assertEqual(d['map name'],'City');self.assertEqual(d['admin code'],'1234567890123456');self.assertEqual(d['password'],'private-roleplay-5678')
 def test_duplicate_keys_sections_controls_and_malformed_text_fail_without_rewrite(self):
  self.call()
  for raw in ['(Basic)\nstarting port=1\n(Owner)\nSTARTING PORT=2\n','(Basic)\n(BASIC)\n','invalid text\n','(Owner)\nbad=value\x00next\n']:
   self.path.write_text(raw)
   with self.assertRaises(Exception):self.call()
   self.assertEqual(self.path.read_text(),raw)
 def test_unsafe_inputs_are_rejected(self):
  for key,value in [('ADMIN_CODE','123'),('JOIN_PASSWORD','short'),('RP_PASSWORD','short'),('RP_USERNAME','HOST/other'),('STARTUP_MAP','../City'),('ADVERTISE_ONLINE','yes'),('MAX_PLAYERS','17')]:
   old=self.values[key];self.values[key]=value
   try:
    with self.assertRaises(ValueError):self.call()
   finally:self.values[key]=old
  for port in ['-1','65536','80']:
   with self.assertRaises(ValueError):self.call(port)
  installer={'__name__':'lac_test'}
  exec((ROOT/'nativearchive/install.py').read_text(),installer)
  trusted=installer['trusted_url'];self.assertEqual(trusted('https://lacrimesonline.com/builds/LAC_Linux_v2.0.1.zip'),'https://lacrimesonline.com/builds/LAC_Linux_v2.0.1.zip')
  for url in ['http://lacrimesonline.com/a','https://evil.lacrimesonline.com/a','https://lacrimesonline.com.evil.example/a','https://user@lacrimesonline.com/a','https://lacrimesonline.com:8443/a','https://lacrimesonline.com/a#other']:
   with self.assertRaises(ValueError):trusted(url)
 def test_symlink_fifo_and_oversized_file_fail_closed(self):
  self.call();self.path.unlink();outside=self.base/'outside';outside.write_text('keep');self.path.symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_text(),'keep');self.path.unlink();os.mkfifo(self.path)
  with self.assertRaises(Exception):self.call()
  self.path.unlink();self.path.write_bytes(b'x'*(2*1024**2))
  with self.assertRaises(Exception):self.call()
if __name__=='__main__':unittest.main()
