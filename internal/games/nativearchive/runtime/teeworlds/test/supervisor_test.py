"""Input and stop behavior are bounded even when Docker attachments end mid-line."""
import io
import signal
import threading
import unittest
from contextlib import redirect_stdout
from unittest.mock import Mock,patch
import supervisor

class Stream:
    def __init__(self,lines):self.lines=iter(lines)
    def readline(self,_limit):return next(self.lines,b'')

class Process:
    def __init__(self):self.stopped=threading.Event();self.code=None;self.terminated=False
    def poll(self):return self.code
    def wait(self,timeout=None):
        if not self.stopped.wait(timeout or 2):raise AssertionError('No real stop command received')
        return self.code
    def terminate(self):self.terminated=True;self.code=-15;self.stopped.set()
    def kill(self):raise AssertionError('Unexpected Kill')

class SupervisorTests(unittest.TestCase):
    def run_cycle(self,lines):
        child=Process();sent=[]
        channel=Mock()
        def send(line,**_kwargs):
            sent.append(line)
            if line==b'shutdown':child.code=0;child.stopped.set()
        channel.send.side_effect=send
        output=io.StringIO()
        with patch.object(supervisor.subprocess,'Popen',return_value=child) as popen, \
             patch.object(supervisor,'EconChannel',return_value=channel), \
             patch.object(supervisor,'bound_udp',return_value=True),redirect_stdout(output):
            result=supervisor.supervise('/fixed/engine',['-f','managed.cfg'],8303,'a'*30,Stream(lines))
        self.assertEqual(result,0);self.assertFalse(child.terminated)
        self.assertEqual(popen.call_args.args[0],['/fixed/engine','-f','managed.cfg'])
        self.assertNotIn('shell',popen.call_args.kwargs)
        self.assertIn('TYRAVEX_TEEWORLDS_READY',output.getvalue())
        return sent
    def test_input_reaches_only_the_private_application_protocol(self):
        self.assertEqual(self.run_cycle([b'echo hello\n',b'shutdown\n']),[b'echo hello',b'shutdown'])
    def test_an_oversized_fragment_discards_its_entire_suffix(self):
        self.assertEqual(self.run_cycle([b'x'*1026,b'shutdown\n',b'echo retained\n',b'shutdown\n']),[b'echo retained',b'shutdown'])
    def test_readiness_failure_never_reports_success(self):
        child=Process();output=io.StringIO()
        with patch.object(supervisor.subprocess,'Popen',return_value=child), \
             patch.object(supervisor.time,'monotonic',side_effect=[0,31]),redirect_stdout(output):
            result=supervisor.supervise('/fixed/engine',[],8303,'a'*30,Stream([]))
        self.assertEqual(result,1);self.assertNotIn('TYRAVEX_TEEWORLDS_READY',output.getvalue());self.assertTrue(child.terminated)
