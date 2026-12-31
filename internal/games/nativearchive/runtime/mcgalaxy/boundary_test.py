"""Linux tests for bounded native maps, managed configuration and atomic installation."""
import gzip,importlib.util,io,json,os,struct,tempfile,unittest
from pathlib import Path
ROOT=Path(__file__).resolve().parents[2]
def load(path):
 spec=importlib.util.spec_from_file_location(path.stem,path);m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m);return m
installer=load(Path(__file__).parent/'install.py');source=load(Path(__file__).parent/'source.py')
config=load(ROOT/'configuration/mcgalaxy.py');level=load(ROOT/'configuration/mcgalaxy_level.py')
scope={};exec((ROOT.parent/'nativeruntime/bounded_file.py').read_text(),scope);config._managed_file=scope['_managed_file'];config.validate_mcgalaxy_level=level.validate_mcgalaxy_level
class Boundary(unittest.TestCase):
 def values(self):return {'SERVER_NAME':'Test ClassiCube','MAX_PLAYERS':'8','ADVERTISE_ONLINE':'false','WORLD_NAME':'main','USE_WHITELIST':'false'}
 def native(self,tail=b''):
  return gzip.compress(struct.pack('<4H',1874,16,16,16)+bytes(10)+bytes(4096)+tail)
 def test_authoritative_port_identity_and_owner_values_preserved(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp);config.configure_mcgalaxy(base,self.values(),'32555')
   p=base/'properties/server.properties';self.assertEqual(p.stat().st_mode&0o777,0o600)
   p.write_text(p.read_text().replace('32555','4444').replace('verify-names = true','verify-names = false')+'\nmotd = Owner message\ndisabled-commands2 = keep\n')
   (base/'levels').mkdir();world=base/'levels/main.lvl';world.write_bytes(self.native())
   config.configure_mcgalaxy(base,self.values(),'32555');text=p.read_text()
   for value in ['port = 32555','verify-names = true','verify-lan-ips = true','UseMySQL = false','motd = Owner message','disabled-commands2 = keep','https://www.classicube.net/heartbeat.jsp']:self.assertIn(value,text)
   self.assertNotIn('4444',text);self.assertEqual(world.read_bytes(),self.native())
 def test_config_symlink_and_case_duplicates_rejected(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp);(base/'properties').mkdir();p=base/'properties/server.properties';outside=base/'outside';outside.write_text('keep');p.symlink_to(outside)
   with self.assertRaises(OSError):config.configure_mcgalaxy(base,self.values(),'32555')
   self.assertEqual(outside.read_text(),'keep');p.unlink();p.write_text('PORT = 1\nport = 2\n')
   with self.assertRaises(ValueError):config.configure_mcgalaxy(base,self.values(),'32555')
 def test_corrupt_or_linked_map_is_not_silently_regenerated(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp);(base/'levels').mkdir();p=base/'levels/main.lvl';p.write_bytes(b'owner-corrupt')
   with self.assertRaises(Exception):config.configure_mcgalaxy(base,self.values(),'32555')
   self.assertEqual(p.read_bytes(),b'owner-corrupt');p.unlink();p.symlink_to(base/'outside')
   with self.assertRaises(OSError):config.configure_mcgalaxy(base,self.values(),'32555')
 def test_bounded_native_level_sections(self):
  for tail in [b'',b'\xbd\0',b'\xbd\0\xfc'+struct.pack('>i',1)+struct.pack('<iI',12,0)]:
   level.validate_mcgalaxy_level(io.BytesIO(self.native(tail)))
  for tail in [b'\xbd\x02',b'\xbd\0\xfc'+struct.pack('>i',-1),b'\xbd\0\xfc'+struct.pack('>i',1)+struct.pack('<iI',4096,0),b'\xbd\0\x51'+struct.pack('>i',1025),b'\xbd\0X']:
   with self.assertRaises(ValueError):level.validate_mcgalaxy_level(io.BytesIO(self.native(tail)))
  with self.assertRaises(ValueError):level.validate_mcgalaxy_level(io.BytesIO(gzip.compress(struct.pack('<4H',1874,2048,2048,2048)+bytes(10))))
 def test_existing_project_is_never_replaced(self):
  with tempfile.TemporaryDirectory() as temp:
   root=Path(temp);(root/'project').mkdir();(root/'project/owner').write_text('keep')
   with self.assertRaises(ValueError):installer.install({'id':'mcgalaxy','artifact':{'sha256':installer.SHA256},'binary':'MCGalaxyCLI_standalone6'},root,root/'missing')
   self.assertEqual((root/'project/owner').read_text(),'keep')
 def test_source_redirects_are_fixed_https(self):
  for url in ['http://github.com/x','https://localhost/x','https://github.com:444/x','https://user:pass@github.com/x','https://github.com/x#fragment']:
   with self.assertRaises(ValueError):source.trusted(url)
if __name__=='__main__':unittest.main()
