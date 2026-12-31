"""Exercise the real descriptor boundary and managed Luanti settings."""
import io
import json
import os
from pathlib import Path
import stat
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile
import install as installer

namespace={};root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('luanti.py').read_text(),namespace)

class LuantiConfiguration(unittest.TestCase):
 def setUp(self):
  temp=tempfile.TemporaryDirectory();self.addCleanup(temp.cleanup);self.root=Path(temp.name);self.target=self.root/'minetest.conf'
 def configure(self):namespace['configure_luanti'](self.root,dict(SERVER_NAME='Tyravex Luanti',MAX_PLAYERS='8',LAN_ONLY='true'),'32176')
 def test_owner_values_persist_and_allocation_is_reapplied(self):
  self.target.write_bytes(b'# Owner world\nport = 1\nfixed_map_seed = 123456\nmax_users = 1\n')
  self.configure();raw=self.target.read_bytes()
  self.assertIn(b'fixed_map_seed = 123456',raw);self.assertIn(b'port = 32176',raw);self.assertIn(b'max_users = 8',raw)
  self.assertIn(b'server_announce = false',raw);self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
  self.configure();self.assertEqual(raw,self.target.read_bytes())
 def test_ambiguous_values_and_oversized_files_remain_unchanged(self):
  for raw in [b'port = 1\nport = 2',b'config = {\nport = 1\n}',b'config = """\nport = 1',b'\xff',b'x'*131073,b'port\r=1']:
   self.target.write_bytes(raw)
   with self.assertRaises((ValueError,UnicodeError,OSError)):self.configure()
   self.assertEqual(self.target.read_bytes(),raw)
 def test_name_cannot_open_an_owner_settings_block(self):
  for name in ['"""', ' { ', 'unsafe\u2028name']:
   with self.assertRaises(ValueError):namespace['configure_luanti'](self.root,dict(SERVER_NAME=name,MAX_PLAYERS='8',LAN_ONLY='true'),'32176')
   self.assertFalse(self.target.exists())
 def test_links_and_fifos_do_not_escape_or_block(self):
  outside=self.root/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
  with self.assertRaises((OSError,ValueError)):self.configure()
  self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
  with self.assertRaises((OSError,ValueError)):self.configure()

class LuantiPackages(unittest.TestCase):
 def setUp(self):
  temp=tempfile.TemporaryDirectory();self.addCleanup(temp.cleanup);self.root=Path(temp.name)
  self.recipe=json.loads(Path(__file__).resolve().parents[1].joinpath('recipes/luanti.json').read_bytes())
  self.engine=self.root/'engine.tar.gz';self.game=self.root/'game.zip'
  self.write_engine('luantiserver')
  prefix='minetest_game-2617ea9081882955f16a98bb0298fab656e351eb'
  with zipfile.ZipFile(self.game,'w') as archive:archive.writestr(prefix+'/game.conf',b'title = Test Game');archive.writestr(prefix+'/mods/default/init.lua',b'-- test data')
 def write_engine(self,target):
  with tarfile.open(self.engine,'w:gz') as archive:
   entry=tarfile.TarInfo('luanti/bin/luantiserver');entry.size=3;archive.addfile(entry,io.BytesIO(b'ELF'))
   alias=tarfile.TarInfo('luanti/bin/minetestserver');alias.type=tarfile.SYMTYPE;alias.linkname=target;archive.addfile(alias)
   directory=tarfile.TarInfo('luanti/games');directory.type=tarfile.DIRTYPE;archive.addfile(directory)
 def download(self,policy,target):target.write_bytes((self.game if policy==self.recipe['supportArtifact'] else self.engine).read_bytes())
 def test_packages_commit_together_without_materializing_the_alias(self):
  with patch.object(installer,'download',side_effect=self.download):installer.install(self.recipe,self.root)
  project=self.root/'project/luanti'
  self.assertTrue((project/'bin/luantiserver').is_file());self.assertFalse((project/'bin/minetestserver').exists())
  self.assertEqual(stat.S_IMODE((project/'games/minetest_game/game.conf').stat().st_mode),0o644)
 def test_other_alias_targets_are_rejected_without_committing(self):
  self.write_engine('../../outside')
  with patch.object(installer,'download',side_effect=self.download),self.assertRaises(ValueError):installer.install(self.recipe,self.root)
  self.assertFalse((self.root/'project').exists())
 def test_game_failure_never_commits_half_an_installation(self):
  def fail(policy,target):
   if policy==self.recipe['supportArtifact']:raise ValueError('NATIVE_ARTIFACT_INTEGRITY_FAILED')
   self.download(policy,target)
  with patch.object(installer,'download',side_effect=fail),self.assertRaises(ValueError):installer.install(self.recipe,self.root)
  self.assertFalse((self.root/'project').exists());self.assertFalse(list(self.root.glob('.native-install-*')))

if __name__=='__main__':unittest.main()
