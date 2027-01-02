"""Exercise managed port restoration, non-following map reads and empty-install guards."""
import json,os,stat,tempfile,types,unittest
from pathlib import Path
from unittest.mock import patch

class NZPBoundary(unittest.TestCase):
 def setUp(self):
  self.temporary=tempfile.TemporaryDirectory();self.root=Path(self.temporary.name);self.base=self.root/'project';(self.base/'nzp/maps').mkdir(parents=True)
  (self.base/'nzp/maps/ndu.bsp').write_bytes(b'original non-game test fixture')
  self.values={'SERVER_NAME':'Tyravex Fixture','MAP_NAME':'ndu','MAX_PLAYERS':'4','SKILL':'1'}
 def tearDown(self):self.temporary.cleanup()
 def test_restores_assigned_port_and_ignores_owner_startup_scripts(self):
  (self.base/'nzp/nzp.rc').write_text('port 11111\nexec arbitrary.cfg\n')
  (self.base/'nzp/.tyravex-managed.cfg').write_text('port 12345\n')
  with patch.object(os,'execv') as executable:launch_nzp(self.base,self.values,'33220')
  self.assertEqual((self.base/'nzp/nzp.rc').read_text(),'// Tyravex-managed dedicated startup.\nstuffcmds\n')
  self.assertIn('port 33220\n',(self.base/'nzp/.tyravex-managed.cfg').read_text());self.assertNotIn('12345',(self.base/'nzp/.tyravex-managed.cfg').read_text())
  self.assertEqual(executable.call_args.args[0],'/opt/tyravex/nzp/nzportable')
  self.assertEqual((self.base/'nzp/.tyravex-managed.cfg').stat().st_mode&0o077,0)
 def test_rejects_path_and_console_injections(self):
  for field,value in [('MAP_NAME','../outside'),('MAP_NAME','ndu;quit'),('SERVER_NAME','a";quit'),('SERVER_NAME','a\nquit')]:
   with self.subTest(field=field,value=value),self.assertRaises(ValueError):launch_nzp(self.base,{**self.values,field:value},'33220')
 def test_does_not_follow_map_symlink(self):
  path=self.base/'nzp/maps/ndu.bsp';path.unlink();path.symlink_to(self.root/'outside')
  with self.assertRaises(OSError):launch_nzp(self.base,self.values,'33220')
 def test_does_not_block_on_map_fifo(self):
  path=self.base/'nzp/maps/ndu.bsp';path.unlink();os.mkfifo(path)
  with self.assertRaises(ValueError):launch_nzp(self.base,self.values,'33220')
 def test_rejects_hardlinked_map(self):
  os.link(self.base/'nzp/maps/ndu.bsp',self.base/'nzp/maps/copy.bsp')
  with self.assertRaises(ValueError):launch_nzp(self.base,self.values,'33220')
 def test_does_not_follow_managed_config_symlink(self):
  outside=self.root/'outside';outside.write_bytes(b'owner data');(self.base/'nzp/.tyravex-managed.cfg').symlink_to(outside)
  with self.assertRaises(OSError):launch_nzp(self.base,self.values,'33220')
  self.assertEqual(outside.read_bytes(),b'owner data')

class NZPInstallBoundary(unittest.TestCase):
 def setUp(self):
  self.temporary=tempfile.TemporaryDirectory();self.root=Path(self.temporary.name)/'app';self.root.mkdir();self.runtime=self.root.parent/'runtime';(self.runtime/'server/nzp/maps').mkdir(parents=True)
  (self.runtime/'server/nzp/maps/ndu.bsp').write_bytes(b'original fixture');(self.runtime/'.tyravex-identity.json').write_text(json.dumps({'engineCommit':ENGINE,'cjsonCommit':CJSON}))
  self.recipe={'id':'nzp','eggKey':'tyravex.nzp.server','artifact':{'sha256':QC_SHA},'binary':'bin/nzp'}
 def tearDown(self):self.temporary.cleanup()
 def test_seeds_fresh_project(self):
  install(self.recipe,self.root,self.runtime);self.assertEqual((self.root/'project/nzp/maps/ndu.bsp').read_bytes(),b'original fixture')
 def test_never_overwrites_existing_owner_data(self):
  (self.root/'project').mkdir();owner=self.root/'project/owner.txt';owner.write_text('keep')
  with self.assertRaises(ValueError):install(self.recipe,self.root,self.runtime)
  self.assertEqual(owner.read_text(),'keep')
 def test_rejects_project_symlink(self):
  (self.root/'project').symlink_to(self.runtime,target_is_directory=True)
  with self.assertRaises(ValueError):install(self.recipe,self.root,self.runtime)
 def test_rejects_runtime_identity_symlink(self):
  target=self.runtime/'.tyravex-identity.json';outside=self.runtime/'other.json';target.rename(outside);target.symlink_to(outside)
  with self.assertRaises(ValueError):install(self.recipe,self.root,self.runtime)
 def test_rejects_runtime_fifo(self):
  os.mkfifo(self.runtime/'server/nzp/fifo')
  with self.assertRaises(ValueError):install(self.recipe,self.root,self.runtime)
 def test_requires_disk_reserve(self):
  with patch.object(shutil,'disk_usage',return_value=types.SimpleNamespace(free=0)),self.assertRaises(ValueError):install(self.recipe,self.root,self.runtime)
 def test_rejects_artifact_substitution(self):
  with self.assertRaises(ValueError):install({**self.recipe,'artifact':{'sha256':'0'*64}},self.root,self.runtime)

if __name__=='__main__':unittest.main()
