"""Draft lifecycle guard: expose readiness only for the assigned discovery/game pair."""
import contextlib
import os
import signal
import subprocess
import sys
import threading
import time
from stdin_supervisor import CancellableApplicationInput
from server_query import query


def supervise(binary, arguments, port, input_stream=None, startup_timeout=90):
    process = subprocess.Popen([str(binary), *arguments], stdin=subprocess.PIPE, close_fds=True)
    stopped = threading.Event()
    failed = threading.Event()
    writer = threading.Lock()
    source = input_stream if input_stream is not None else CancellableApplicationInput(sys.stdin.fileno(), stopped)

    def send(raw):
        with writer, contextlib.suppress(BrokenPipeError, OSError):
            if not process.stdin.closed:
                process.stdin.write(raw + b"\n")
                process.stdin.flush()

    def stop(_signal=None, _frame=None):
        if not stopped.is_set():
            stopped.set()
            send(b"quit")

    def relay():
        try:
            while process.poll() is None and not stopped.is_set():
                raw = source.readline(1026)
                if not raw:
                    stopped.wait(0.05)
                    continue
                if len(raw) > 1025 or not raw.endswith(b"\n"):
                    while raw and not raw.endswith(b"\n") and not stopped.is_set():
                        raw = source.readline(1026)
                    continue
                line = raw[:-1]
                if not line or any(value < 32 or value == 127 for value in line):
                    continue
                if line.strip() == b"quit":
                    stop()
                else:
                    send(line)
        except (BrokenPipeError, OSError, ValueError):
            return

    def confirm_allocation():
        deadline = time.monotonic() + startup_timeout
        while process.poll() is None and not stopped.is_set() and time.monotonic() < deadline:
            try:
                current = query(port + 1, timeout=0.5)
            except (OSError, ValueError):
                stopped.wait(0.25)
                continue
            if current["port"] != port:
                failed.set()
                print("NATIVE_SUPERTUXKART_ALLOCATION_MISMATCH", flush=True)
                stop()
                return
            print("TYRAVEX_SUPERTUXKART_READY", flush=True)
            return
        if process.poll() is None and not stopped.is_set():
            failed.set()
            print("NATIVE_SUPERTUXKART_DISCOVERY_TIMEOUT", flush=True)
            stop()

    previous = {number: signal.signal(number, stop) for number in (signal.SIGINT, signal.SIGTERM)}
    reader = threading.Thread(target=relay, name="supertuxkart-input", daemon=True)
    guard = threading.Thread(target=confirm_allocation, name="supertuxkart-readiness", daemon=True)
    try:
        reader.start(); guard.start()
        result = process.wait()
        return 1 if failed.is_set() else result if result >= 0 else 128 - result
    finally:
        stopped.set()
        with writer, contextlib.suppress(BrokenPipeError, OSError):
            process.stdin.close()
        reader.join(timeout=1); guard.join(timeout=1)
        for number, handler in previous.items():
            signal.signal(number, handler)
