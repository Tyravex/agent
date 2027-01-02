"""Keep unexpected process failures distinct from confirmed upstream saving stops."""
import os
from pathlib import Path
import subprocess
import sys
import unittest


@unittest.skipUnless(os.name == 'posix', 'The production PTY supervisor requires Linux')
class SupervisorTests(unittest.TestCase):
    def run_child(self, body, lines=b''):
        # A tiny local child exercises PTY and real exit codes without game/network data.
        root=Path(__file__).resolve().parents[1]
        wrapper='''import io,sys,time
import supervisor
supervisor.listening=lambda _port:True
class Input(io.BytesIO):
    def readline(self,size=-1):
        time.sleep(.15)
        return super().readline(size)
raise SystemExit(supervisor.supervise(sys.executable,['-u','-c',sys.argv[1]],30303,Input(bytes.fromhex(sys.argv[2]))))
'''
        env=dict(os.environ,PYTHONPATH=str(root)+os.pathsep+os.environ.get('PYTHONPATH',''))
        return subprocess.run([sys.executable,'-B','-c',wrapper,body,lines.hex()],
                              capture_output=True,env=env,timeout=8)

    def test_failure_before_readiness_is_not_success(self):
        result=self.run_child('raise SystemExit(1)')
        self.assertEqual(result.returncode,1)
        self.assertNotIn(b'TYRAVEX_TACHYON_STOPPED',result.stdout)

    def test_unexpected_exit_after_readiness_is_not_success(self):
        result=self.run_child("import time;print('[Server] SERVER STARTED.');time.sleep(.1);raise SystemExit(1)")
        self.assertEqual(result.returncode,1)
        self.assertIn(b'TYRAVEX_TACHYON_READY',result.stdout)

    def test_requested_stop_without_exact_confirmation_is_not_success(self):
        result=self.run_child("import sys;print('[Server] SERVER STARTED.');assert input()=='/exit';print('Game server stopped');raise SystemExit(1)",b'/exit\n')
        self.assertEqual(result.returncode,1)

    def test_confirmation_before_stop_does_not_authorize_success(self):
        result=self.run_child("print('[Server] SERVER STARTED.');print('[Server] Game server stopped');assert input()=='/exit';raise SystemExit(1)",b'/exit\n')
        self.assertEqual(result.returncode,1)

    def test_confirmed_requested_stop_normalizes_original_exit_one(self):
        result=self.run_child("print('[Server] SERVER STARTED.');assert input()=='/exit';print('[Server] Game server stopped');raise SystemExit(1)",b'/exit\n')
        self.assertEqual(result.returncode,0,result.stderr)
        self.assertIn(b'TYRAVEX_TACHYON_STOPPED',result.stdout)

    def test_control_bytes_and_oversized_suffix_are_not_commands(self):
        body="print('[Server] SERVER STARTED.');assert input()=='/help';print('OWN_HELP_ACK');assert input()=='/exit';print('[Server] Game server stopped');raise SystemExit(1)"
        result=self.run_child(body,b'bad\x00line\n'+b'a'*1600+b'/exit\n/help\n/exit\n')
        self.assertEqual(result.returncode,0,result.stderr)
        self.assertIn(b'OWN_HELP_ACK',result.stdout)


if __name__=='__main__':unittest.main()
