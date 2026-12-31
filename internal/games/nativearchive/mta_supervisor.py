"""Relay the application console while removing the vendor's join-password echo."""
import contextlib
import os
import signal
import subprocess
import sys
import threading
import time


def mta_redacted_chunks(chunks, secret):
    pending = b''
    for chunk in chunks:
        if not secret:
            yield chunk
            continue
        pending += chunk
        while True:
            index = pending.find(secret)
            if index < 0:
                # Keep only a suffix that really matches a token prefix. Ordinary
                # lines must reach the console immediately, without a hidden tail.
                keep = next((size for size in range(min(len(secret)-1, len(pending)), 0, -1)
                    if pending.endswith(secret[:size])), 0)
                count = len(pending)-keep
                if count:
                    yield pending[:count]
                    pending = pending[count:]
                break
            yield pending[:index]+b'[REDACTED]'
            pending = pending[index+len(secret):]
    if pending:
        yield pending


def supervise_mta(binary, arguments, input_stream=None):
    process = subprocess.Popen([str(binary), *arguments], stdin=subprocess.PIPE,
        stdout=subprocess.PIPE, stderr=subprocess.STDOUT, close_fds=True, umask=0o077)
    writer = threading.Lock()
    input_stream = input_stream if input_stream is not None else sys.stdin.buffer
    secret = os.environ.get('SERVER_PASSWORD', '').encode('utf-8')

    def send(line):
        with writer, contextlib.suppress(BrokenPipeError, OSError):
            if not process.stdin.closed:
                process.stdin.write(line+b'\n')
                process.stdin.flush()

    def output():
        chunks = iter(lambda: os.read(process.stdout.fileno(), 4096), b'')
        for raw in mta_redacted_chunks(chunks, secret):
            sys.stdout.buffer.write(raw)
            sys.stdout.buffer.flush()

    def relay():
        while process.poll() is None:
            raw = input_stream.readline(1026)
            if not raw:
                time.sleep(.05)
                continue
            if len(raw) > 1025 or not raw.endswith(b'\n'):
                # Never execute a trailing fragment of a discarded oversized input.
                while raw and not raw.endswith(b'\n'):
                    raw = input_stream.readline(1026)
                continue
            line = raw[:-1]
            if line and all(value >= 32 and value != 127 for value in line):
                send(line)
                if line.strip() == b'shutdown':
                    return

    def request_stop(_number, _frame):
        # A normal signal requests application shutdown, never an implicit kill.
        send(b'shutdown')

    previous = {number: signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    reader = threading.Thread(target=output, name='mta-private-output', daemon=True)
    try:
        reader.start()
        threading.Thread(target=relay, name='mta-input', daemon=True).start()
        result = process.wait()
        reader.join()
        return result if result >= 0 else 128-result
    finally:
        with writer, contextlib.suppress(BrokenPipeError, OSError):
            process.stdin.close()
        process.stdout.close()
        for number, handler in previous.items():
            signal.signal(number, handler)
