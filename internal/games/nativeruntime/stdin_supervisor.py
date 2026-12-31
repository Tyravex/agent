"""Own child stdin across Docker attachments and finish reviewed native stop commands with EOF."""
import contextlib
import os
import select
import signal
import subprocess
import sys
import threading
import time


class CancellableApplicationInput:
    """Read the real container descriptor without a buffered-reader lock at interpreter shutdown."""
    def __init__(self, descriptor, cancelled):
        self.descriptor, self.cancelled, self.buffer = descriptor, cancelled, bytearray()

    def readline(self, limit):
        while not self.cancelled.is_set():
            end = self.buffer.find(b"\n")
            if end >= 0 or len(self.buffer) >= limit:
                count = min(end + 1 if end >= 0 else len(self.buffer), limit)
                line = bytes(self.buffer[:count])
                del self.buffer[:count]
                return line
            ready, _, _ = select.select([self.descriptor], [], [], .1)
            if not ready:
                continue
            chunk = os.read(self.descriptor, 4096)
            if chunk:
                self.buffer.extend(chunk)
            else:
                # An attachment can end while the persistent application still accepts the next one.
                self.cancelled.wait(.05)
        return b""


def supervise_application(binary, arguments, input_stream=None, stop_command=b"exit",
                          stop_aliases=(), signal_command=None):
    process = subprocess.Popen([str(binary), *arguments], stdin=subprocess.PIPE, close_fds=True)
    lock, cancelled = threading.Lock(), threading.Event()
    stream = input_stream if input_stream is not None else CancellableApplicationInput(sys.stdin.fileno(), cancelled)

    def close_input():
        with lock, contextlib.suppress(BrokenPipeError, OSError):
            if not process.stdin.closed:
                process.stdin.close()

    def relay():
        try:
            while not cancelled.is_set():
                raw = stream.readline(1026)
                if not raw:
                    if process.poll() is not None or cancelled.wait(.05):
                        return
                    continue
                if len(raw) > 1025 or not raw.endswith(b"\n"):
                    # Discard the complete oversized line; never execute its remaining suffix.
                    while raw and not raw.endswith(b"\n") and not cancelled.is_set():
                        raw = stream.readline(1026)
                    continue
                line = raw[:-1]
                if not line or any(value < 32 or value == 127 for value in line):
                    continue
                stopping = line.strip() in (stop_command, *stop_aliases)
                with lock:
                    if process.stdin.closed:
                        return
                    process.stdin.write((stop_command if stopping else line) + b"\n")
                    process.stdin.flush()
                if stopping:
                    # Some native console threads join only after stdin ends, even after quit.
                    close_input()
                    cancelled.set()
                    return
        except (BrokenPipeError, OSError, ValueError):
            return

    def request_stop(_number, _frame):
        if signal_command is None:
            with contextlib.suppress(ProcessLookupError):
                process.send_signal(signal.SIGINT)
        else:
            with lock, contextlib.suppress(BrokenPipeError, OSError):
                if not process.stdin.closed:
                    process.stdin.write(signal_command + b"\n")
                    process.stdin.flush()
        close_input()
        cancelled.set()

    previous = {number: signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    reader = threading.Thread(target=relay, name="application-stdin", daemon=True)
    try:
        reader.start()
        # A nonresponsive game remains alive for operator recovery; this helper never sends Kill.
        result = process.wait()
        return result if result >= 0 else 128 - result
    finally:
        cancelled.set()
        close_input()
        reader.join(timeout=1)
        for number, handler in previous.items():
            signal.signal(number, handler)
