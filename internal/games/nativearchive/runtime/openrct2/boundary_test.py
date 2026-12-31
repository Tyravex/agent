"""Linux negative tests for owner files, atomic installation and compiled download boundaries."""
import importlib.util,json,os,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
def load(path):
 spec=importlib.util.spec_from_file_location(path.stem,path);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m);return m
installer=load(Path(__file__).parent/'install.py');source=load(Path(__file__).parent/'source.py')
config=load(ROOT/'configuration/openrct2.py');supervisor=load(ROOT/'openrct2_supervisor.py')
scope={};exec((ROOT.parent/'nativeruntime/bounded_file.py').read_text(),scope);config._managed_file=scope['_managed_file']
class Boundary(unittest.TestCase):
 def values(self):return {'SERVER_NAME':'Test Park','MAX_PLAYERS':'8','ADVERTISE_ONLINE':'false','PAUSE_EMPTY':'true','JOIN_PASSWORD':'private-1234567'}
 def test_allocation_password_owner_values_and_world_preserved(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp);save=base/'userdata/save';save.mkdir(parents=True);(save/'seed.sv6').write_bytes(b'seed')
   self.assertEqual(config.configure_openrct2(base,self.values(),'32540'),'userdata/save/seed.sv6')
   p=base/'userdata/config.ini';self.assertEqual(p.stat().st_mode&0o777,0o600)
   p.write_text(p.read_text().replace('32540','4444')+'\n[owner]\nkeep = true\n')
   (save/'managed.park').write_bytes(b'owner-world')
   self.assertEqual(config.configure_openrct2(base,self.values(),'32540'),'userdata/save/managed.park')
   text=p.read_text();self.assertIn('default_port = 32540',text);self.assertNotIn('4444',text);self.assertIn('keep = true',text)
   self.assertEqual((save/'managed.park').read_bytes(),b'owner-world')
   self.assertIsNotNone(supervisor.openrct2_save_stamp(base))
   (save/'managed.park').unlink();(save/'managed.park').symlink_to(save/'seed.sv6')
   self.assertIsNone(supervisor.openrct2_save_stamp(base))
   with self.assertRaises(OSError):config.configure_openrct2(base,self.values(),'32540')
 def test_config_symlink_and_duplicate_keys_rejected(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp);(base/'userdata').mkdir();p=base/'userdata/config.ini';outside=base/'outside';outside.write_text('keep')
   p.symlink_to(outside)
   with self.assertRaises(OSError):config.configure_openrct2(base,self.values(),'32540')
   self.assertEqual(outside.read_text(),'keep');p.unlink();p.write_text('[network]\ndefault_port=1\ndefault_port=2\n')
   with self.assertRaises(Exception):config.configure_openrct2(base,self.values(),'32540')
 def test_original_project_is_never_replaced(self):
  with tempfile.TemporaryDirectory() as temp:
   root=Path(temp);(root/'project').mkdir();(root/'project/owner').write_text('keep')
   r={'id':'openrct2','artifact':{'sha256':installer.SHA256},'binary':'bin/openrct2-cli'}
   with self.assertRaises(ValueError):installer.install(r,root,root/'missing',root/'seed')
   self.assertEqual((root/'project/owner').read_text(),'keep')
 def test_source_redirects_and_paths_are_not_general_downloads(self):
  for url in ['http://github.com/x','https://localhost/x','https://github.com:444/x','https://user:pass@github.com/x']:
   with self.assertRaises(ValueError):source.trusted(url)
  for path in ['../bad','/absolute','x/y.mp3','x\\\\bad','x/y.mid']:
   with self.assertRaises(ValueError):source.safe_path(path)
if __name__=='__main__':unittest.main()
