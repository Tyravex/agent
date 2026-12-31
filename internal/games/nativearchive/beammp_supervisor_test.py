import io
from pathlib import Path
import sys
import unittest
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
from nativearchive.beammp_supervisor import supervise_beammp


class BeamMPInputTests(unittest.TestCase):
    def test_exit_delivers_application_command_and_eof(self):
        script="import sys; assert sys.stdin.read()=='version\\nexit\\n'"
        self.assertEqual(supervise_beammp(Path(sys.executable),['-c',script],io.BytesIO(b'version\nexit\n')),0)

    def test_oversized_input_is_discarded_as_one_line(self):
        script="import sys; assert sys.stdin.read()=='exit\\n'"
        self.assertEqual(supervise_beammp(Path(sys.executable),['-c',script],io.BytesIO(b'x'*3000+b'\nexit\n')),0)

    def test_temporary_docker_detach_eof_does_not_disable_future_console_commands(self):
        class ReattachedInput:
            def __init__(self): self.parts=iter([b'',b'version\n',b'',b'exit\n'])
            def readline(self, _limit): return next(self.parts,b'')
        script="import sys; assert sys.stdin.read()=='version\\nexit\\n'"
        self.assertEqual(supervise_beammp(Path(sys.executable),['-c',script],ReattachedInput()),0)


class ReviewedStopInputTests(unittest.TestCase):
    def test_limbo_stop_uses_application_line_and_closes_child_pipe(self):
        from nativeruntime.stdin_supervisor import supervise_application
        script="import sys; assert sys.stdin.read()=='help\\nstop\\n'"
        self.assertEqual(supervise_application(Path(sys.executable),['-c',script],io.BytesIO(b'help\nstop\n'),stop_command=b'stop'),0)


if __name__=='__main__':unittest.main()
