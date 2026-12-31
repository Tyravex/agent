"""Linux file-boundary tests; no network or upstream build execution."""
import importlib.util,json,os,tempfile,unittest
from pathlib import Path

ROOT=Path(__file__).resolve().parents[2]
def load(path):
 spec=importlib.util.spec_from_file_location(path.stem,path);module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module);return module
installer=load(Path(__file__).parent/'install.py')
config=load(ROOT/'configuration/openra.py')
scope={};exec((ROOT.parent/'nativeruntime/bounded_file.py').read_text(),scope);config._managed_file=scope['_managed_file']

class Boundary(unittest.TestCase):
 def test_secret_is_private_and_never_uses_user_port(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp)/'project';base.mkdir();values={'GAME_MOD':'ra','SERVER_NAME':'Test server','JOIN_PASSWORD':'private-1234567','ADVERTISE_ONLINE':'false','ENABLE_SINGLEPLAYER':'true'}
   config.configure_openra(base,values,'32540');target=base.parent/'.native-openra/ra/settings.yaml'
   self.assertEqual(target.stat().st_mode&0o777,0o600);self.assertEqual(target.read_text(),'Server:\n\tPassword: private-1234567\n')
   target.unlink();target.symlink_to(base/'outside')
   with self.assertRaises(OSError):config.configure_openra(base,values,'32540')
   self.assertFalse((base/'outside').exists())
 def test_bad_values_do_not_create_configuration(self):
  with tempfile.TemporaryDirectory() as temp:
   base=Path(temp)/'project';base.mkdir();values={'GAME_MOD':'../ra','SERVER_NAME':'Test','JOIN_PASSWORD':'','ADVERTISE_ONLINE':'false','ENABLE_SINGLEPLAYER':'true'}
   with self.assertRaises(ValueError):config.configure_openra(base,values,'32540')
   self.assertFalse((base.parent/'.native-openra').exists())
 def test_installer_is_atomic_and_refuses_existing_or_symlink_input(self):
  with tempfile.TemporaryDirectory() as temp:
   root=Path(temp);source=root/'source';source.mkdir();(source/'bin').mkdir();app=root/'app';app.mkdir()
   (source/'.tyravex-openra-source.json').write_text(json.dumps({'version':'playtest-20261026','sha256':installer.SHA256,'bytes':36820794}))
   for name in ['OpenRA.Server.dll','OpenRA.Game.dll','OpenRA.Mods.Common.dll','OpenRA.Mods.Cnc.dll','OpenRA.Mods.D2k.dll']:(source/'bin'/name).write_bytes(b'MZtest')
   recipe={'id':'openra','artifact':{'sha256':installer.SHA256},'binary':'bin/OpenRA.Server.dll'}
   (source/'bad-link').symlink_to('/etc/passwd')
   with self.assertRaises(ValueError):installer.install(recipe,app,source)
   self.assertFalse((app/'project').exists());(source/'bad-link').unlink()
   installer.install(recipe,app,source);(app/'project/owner').write_text('keep')
   with self.assertRaises(ValueError):installer.install(recipe,app,source)
   self.assertEqual((app/'project/owner').read_text(),'keep')
if __name__=='__main__':unittest.main()
