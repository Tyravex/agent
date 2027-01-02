"""Exercise the guard with a small local stdin fixture, never a game or real account."""
import io
from pathlib import Path
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

import supervisor

FIXTURE = "import sys;\nfor line in sys.stdin:\n if line.strip()=='quit': break\n"


class DelayedQuit:
    def readline(self, _limit):
        time.sleep(0.15)
        return b"quit\n"


class SupervisorTests(unittest.TestCase):
    def test_normal_allocation_and_quit_finish_zero(self):
        with patch.object(supervisor, "query", return_value={"port": 30100}), patch("builtins.print") as output:
            code = supervisor.supervise(sys.executable, ["-B", "-c", FIXTURE], 30100, input_stream=DelayedQuit())
        self.assertEqual(code, 0)
        output.assert_called_once_with("TYRAVEX_SUPERTUXKART_READY", flush=True)

    def test_reported_random_port_fails_closed_and_requests_normal_quit(self):
        with patch.object(supervisor, "query", return_value={"port": 31000}), patch("builtins.print") as output:
            code = supervisor.supervise(sys.executable, ["-B", "-c", FIXTURE], 30100, input_stream=io.BytesIO())
        self.assertEqual(code, 1)
        output.assert_called_once_with("NATIVE_SUPERTUXKART_ALLOCATION_MISMATCH", flush=True)

    def test_unavailable_discovery_times_out_without_a_success_marker(self):
        with patch.object(supervisor, "query", side_effect=TimeoutError), patch("builtins.print") as output:
            code = supervisor.supervise(sys.executable, ["-B", "-c", FIXTURE], 30100, input_stream=io.BytesIO(), startup_timeout=0.1)
        self.assertEqual(code, 1)
        output.assert_called_once_with("NATIVE_SUPERTUXKART_DISCOVERY_TIMEOUT", flush=True)

    def test_early_native_failure_is_not_converted_to_success(self):
        with patch.object(supervisor, "query", side_effect=TimeoutError), patch("builtins.print") as output:
            code = supervisor.supervise(sys.executable, ["-B", "-c", "raise SystemExit(4)"], 30100, input_stream=io.BytesIO())
        self.assertEqual(code, 4)
        output.assert_not_called()

    def test_oversized_console_line_is_fully_discarded(self):
        with tempfile.TemporaryDirectory() as directory:
            target = Path(directory) / "commands.txt"
            program = ("import pathlib,sys; p=pathlib.Path(sys.argv[1]);\n"
                       "with p.open('w') as stream:\n"
                       " for line in sys.stdin:\n"
                       "  stream.write(line);stream.flush()\n"
                       "  if line.strip()=='quit': break\n")
            source = io.BytesIO(b"a" * 1500 + b"help\n" + b"help\n" + b"quit\n")
            with patch.object(supervisor, "query", side_effect=TimeoutError):
                code = supervisor.supervise(sys.executable, ["-B", "-c", program, str(target)], 30100, input_stream=source)
            self.assertEqual(code, 0)
            self.assertEqual(target.read_text(), "help\nquit\n")


if __name__ == "__main__":
    unittest.main(verbosity=2)
