"""Exercise native-style config rewrites with real child processes, without a game server."""
import os,sys,tempfile,unittest,signal,threading
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/renown_supervisor.py').read_text(),namespace)
class RenownSupervisor(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
  self.config=self.base/'Renown_Combat/Saved/Config/LinuxServer';self.config.mkdir(parents=True)
  self.names=['Game.ini','Engine.ini','OnlineSubsystemRedpointEOS.ini']
  for name in self.names:(self.config/name).write_text('; owner comment\n[OwnerRules]\nRule=keep\n')
 def call(self,code):
  script="import pathlib,sys; p=pathlib.Path(sys.argv[1]); [(p/n).write_text('native rewrite') for n in sys.argv[3:]]; (p/'world-owner.sav').write_text('new world data'); sys.exit(int(sys.argv[2]))"
  return namespace['launch_renown'](Path(sys.executable),['-c',script,str(self.config),str(code),*self.names],self.base)
 def test_restores_only_owner_configuration_after_native_clean_shutdown(self):
  self.assertEqual(self.call(130),130)
  for name in self.names:
   self.assertIn('; owner comment',(self.config/name).read_text())
   self.assertEqual((self.config/name).stat().st_mode&0o777,0o600)
  self.assertEqual((self.config/'world-owner.sav').read_text(),'new world data')
 def test_preserves_nonzero_crash_result_without_claiming_recovery(self):
  self.assertEqual(self.call(7),7)
  for name in self.names:self.assertEqual((self.config/name).read_text(),'native rewrite')
 def test_symlink_configuration_is_rejected_before_child_launch(self):
  p=self.config/'Game.ini';p.unlink();outside=self.base/'outside';outside.write_text('untouched');p.symlink_to(outside)
  with self.assertRaises(Exception):self.call(130)
  self.assertEqual(outside.read_text(),'untouched');self.assertFalse((self.config/'world-owner.sav').exists())
 def test_early_stop_is_deferred_until_native_world_ready(self):
  script="import pathlib,signal,sys,time; p=pathlib.Path(sys.argv[1]); ready=[False]; signal.signal(signal.SIGINT,lambda *_:sys.exit(130 if ready[0] else 7)); time.sleep(0.4); ready[0]=True; print('Bringing World /Game/Core/Maps/AlgaraIsle/RSurv-AlgaraIsle_p',flush=True); p.write_text('ready'); time.sleep(15); sys.exit(9)"
  timer=threading.Timer(0.15,lambda:os.kill(os.getpid(),signal.SIGINT));timer.start()
  try:
   code=namespace['launch_renown'](Path(sys.executable),['-c',script,str(self.config/'readiness-proof')],self.base)
  finally:timer.cancel();timer.join(timeout=1)
  self.assertEqual(code,130);self.assertEqual((self.config/'readiness-proof').read_text(),'ready')
if __name__=='__main__':unittest.main()
