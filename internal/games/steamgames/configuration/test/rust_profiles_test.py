"""Check installation receipts without starting a game or exposing control credentials."""
import os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3]
namespace={'os':os,'stat':stat}
for path in [ROOT/'nativeruntime/bounded_file.py',ROOT/'steamgames/configuration/rust.py']:exec(path.read_text(),namespace)
class RustBranches(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.app=Path(self.temp.name);self.base=self.app/'project';self.base.mkdir()
  self.real_open=os.open
  def local_open(path,*args,**kw):return self.real_open(self.app if path=='/app' else path,*args,**kw)
  p=patch('os.open',local_open);p.start();self.addCleanup(p.stop)
  p=patch.dict(os.environ,{'TYRAVEX_GAME_HOST_PORT':'32950'});p.start();self.addCleanup(p.stop)
 def call(self,profile):namespace['configure_rust']({'selectedProfile':profile},self.base)
 def marker(self,value):p=self.app/'.rust-install-branch';p.write_bytes(value);p.chmod(0o600);return p
 def test_existing_stable_without_marker_remains_compatible(self):self.call('standard');self.call('auto-wipe')
 def test_staging_without_installation_rejected_before_configuration(self):
  with self.assertRaises(Exception):self.call('staging')
  self.assertFalse((self.app/'.rust-control.json').exists())
 def test_matching_installation_preserves_owner_files_and_assigned_ports(self):
  self.marker(b'staging\n');self.call('staging');cfg=self.base/'server/tyravex/cfg/server.cfg';cfg.write_text('server.port 1\n# owner note\n')
  self.call('staging');self.assertIn('# owner note',cfg.read_text());self.assertIn('server.port 32950',cfg.read_text());self.assertNotIn('server.port 1\n',cfg.read_text())
 def test_both_cross_branch_profile_changes_fail_without_mutation(self):
  for branch,selected in [('public','staging'),('staging','standard')]:
   self.marker((branch+'\n').encode())
   with self.assertRaises(Exception):self.call(selected)
   self.assertFalse((self.app/'.rust-control.json').exists())
 def test_symlink_fifo_hardlink_and_public_marker_are_rejected(self):
  p=self.app/'.rust-install-branch';target=self.app/'owner-file';target.write_bytes(b'staging\n');target.chmod(0o600)
  for kind in ['symlink','fifo','hardlink','public']:
   if kind=='symlink':p.symlink_to(target)
   elif kind=='fifo':os.mkfifo(p)
   elif kind=='hardlink':os.link(target,p)
   else:p.write_bytes(b'staging\n');p.chmod(0o644)
   try:
    with self.assertRaises(Exception):self.call('staging')
    self.assertEqual(target.read_bytes(),b'staging\n')
   finally:p.unlink()

class RustInstallationReceipts(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.app=Path(self.temp.name);self.directory=self.app/'project/steamapps';self.directory.mkdir(parents=True);self.manifest=self.directory/'appmanifest_258550.acf'
  real_open=os.open
  def local_open(path,*args,**kw):return real_open(self.app if path=='/app' else path,*args,**kw)
  p=patch('os.open',local_open);p.start();self.addCleanup(p.stop)
 def call(self,branch):
  import sys
  with patch.object(sys,'argv',['receipt',branch]):exec((ROOT/'steamgames/configuration/rust_installation.py').read_text(),{})
 def seed(self,beta='staging',flags='4',app='258550'):
  self.manifest.write_text('"appid" "'+app+'"\n"StateFlags" "'+flags+'"\n"buildid" "27807961"\n'+('"BetaKey" "'+beta+'"\n' if beta else ''))
 def test_complete_staging_commits_private_receipt(self):
  self.seed();self.call('staging');p=self.app/'.rust-install-branch';self.assertEqual(p.read_bytes(),b'staging\n');self.assertEqual(p.stat().st_mode&0o777,0o600)
 def test_public_without_beta_key_is_supported(self):self.seed('');self.call('public');self.assertEqual((self.app/'.rust-install-branch').read_bytes(),b'public\n')
 def test_wrong_branch_incomplete_and_wrong_application_never_commit(self):
  p=self.app/'.rust-install-branch';p.write_bytes(b'public\n')
  for beta,flags,app in [('public','4','258550'),('','4','258550'),('staging','6','258550'),('staging','4','1')]:
   self.seed(beta,flags,app)
   with self.assertRaises(SystemExit):self.call('staging')
   self.assertEqual(p.read_bytes(),b'public\n')
 def test_manifest_symlink_fifo_and_oversize_are_rejected(self):
  target=self.app/'owner-file';target.write_bytes(b'owner-data')
  for kind in ['symlink','fifo','oversize']:
   if kind=='symlink':self.manifest.symlink_to(target)
   elif kind=='fifo':os.mkfifo(self.manifest)
   else:self.manifest.write_bytes(b'x'*131073)
   try:
    with self.assertRaises((SystemExit,OSError)):self.call('staging')
    self.assertFalse((self.app/'.rust-install-branch').exists());self.assertEqual(target.read_bytes(),b'owner-data')
   finally:self.manifest.unlink()
 def test_atomic_receipt_replaces_link_without_mutating_owner_target(self):
  self.seed();target=self.app/'owner-file';target.write_bytes(b'owner-data');p=self.app/'.rust-install-branch';p.symlink_to(target);self.call('staging');self.assertFalse(p.is_symlink());self.assertEqual(target.read_bytes(),b'owner-data')
