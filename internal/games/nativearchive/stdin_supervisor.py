"""Own application stdin so reviewed stop commands can finish independently of Docker attach."""
import contextlib
import signal
import subprocess
import sys
import threading
import time


def supervise_application(binary, arguments, input_stream=None, stop_command=b'exit'):
    process = subprocess.Popen([str(binary), *arguments], stdin=subprocess.PIPE, close_fds=True)
    lock = threading.Lock()
    input_stream = input_stream if input_stream is not None else sys.stdin.buffer

    def close_input():
        with lock, contextlib.suppress(BrokenPipeError, OSError):
            if not process.stdin.closed:
                process.stdin.close()

    def relay():
        try:
            while True:
                raw = input_stream.readline(1026)
                if not raw:
                    # Docker detach can yield temporary EOF; a later attach must still accept commands.
                    if process.poll() is not None:
                        return
                    time.sleep(0.05)
                    continue
                if len(raw) > 1025 or not raw.endswith(b'\n'):
                    # Discard the whole oversized line; never execute its remaining suffix.
                    while raw and not raw.endswith(b'\n'):
                        raw = input_stream.readline(1026)
                    continue
                line = raw[:-1]
                if not line or any(value < 32 or value == 127 for value in line):
                    continue
                with lock:
                    if process.stdin.closed:
                        return
                    process.stdin.write(line+b'\n')
                    process.stdin.flush()
                if line.strip() == stop_command:
                    close_input()
                    return
        except (BrokenPipeError, OSError):
            return

    def request_stop(number, _frame):
        with contextlib.suppress(ProcessLookupError):
            process.send_signal(signal.SIGINT)
        close_input()

    previous = {number:signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    try:
        threading.Thread(target=relay, name='application-stdin', daemon=True).start()
        # A nonresponsive game remains running for the normal stop timeout; no implicit kill is sent.
        result = process.wait()
        return result if result >= 0 else 128-result
    finally:
        close_input()
        for number, handler in previous.items():
            signal.signal(number, handler)
