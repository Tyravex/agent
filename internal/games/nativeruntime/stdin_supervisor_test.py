"""Exercise shared stdin, aliases, detach and signal shutdown without a real game."""
import io,os,select,signal,subprocess,sys,tempfile,unittest
from pathlib import Path
from nativeruntime.stdin_supervisor import supervise_application
class ApplicationInputTests(unittest.TestCase):
 def test_quit_alias_sends_canonical_command_and_eof(self):
  script="import sys; assert sys.stdin.read()=='perf\\nquit\\n'"
  self.assertEqual(supervise_application(Path(sys.executable),['-c',script],io.BytesIO(b'perf\nexit\n'),stop_command=b'quit',stop_aliases=(b'exit',)),0)
 def test_temporary_detach_keeps_future_input(self):
  class Reattached:
   def __init__(self):self.values=iter([b'',b'help\n',b'',b'stop\n'])
   def readline(self,_limit):return next(self.values,b'')
  script="import sys; assert sys.stdin.read()=='help\\nstop\\n'"
  self.assertEqual(supervise_application(Path(sys.executable),['-c',script],Reattached(),stop_command=b'stop'),0)
 def test_oversized_and_control_lines_do_not_execute_suffixes(self):
  script="import sys; assert sys.stdin.read()=='quit\\n'"
  self.assertEqual(supervise_application(Path(sys.executable),['-c',script],io.BytesIO(b'x'*4000+b'\ninvalid\x00line\nquit\n'),stop_command=b'quit'),0)
 def test_child_failure_is_not_reported_as_success(self):
  self.assertEqual(supervise_application(Path(sys.executable),['-c','raise SystemExit(7)'],io.BytesIO()),7)
 def test_signal_uses_native_command_eof_and_cancels_real_descriptor_reader(self):
  with tempfile.TemporaryDirectory() as temp:
   marker=Path(temp)/'saved'
   child="import pathlib,sys; print('READY',flush=True); assert sys.stdin.read()=='quit\\n'; pathlib.Path(sys.argv[1]).write_text('saved')"
   wrapper="import sys;sys.path.insert(0,sys.argv[1]);from nativeruntime.stdin_supervisor import supervise_application;from pathlib import Path;raise SystemExit(supervise_application(Path(sys.executable),['-c',sys.argv[2],sys.argv[3]],stop_command=b'quit',signal_command=b'quit'))"
   proc=subprocess.Popen([sys.executable,'-c',wrapper,str(Path(__file__).resolve().parent.parent),child,str(marker)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.PIPE)
   try:
    self.assertTrue(select.select([proc.stdout],[],[],4)[0]);self.assertEqual(proc.stdout.readline(),b'READY\n')
    proc.send_signal(signal.SIGTERM);out,err=proc.communicate(timeout=5)
    self.assertEqual(proc.returncode,0,err.decode());self.assertEqual(marker.read_text(),'saved');self.assertNotIn(b'Fatal Python',err)
   finally:
    if proc.poll() is None:proc.kill();proc.wait()
if __name__=='__main__':unittest.main()
