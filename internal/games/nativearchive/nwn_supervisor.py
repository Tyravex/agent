"""NWN needs a real terminal and an acknowledged checkpoint before a managed quit."""
import contextlib
import errno
import os
import re
import signal
import subprocess
import sys
import termios
import threading
import time


def supervise_nwn(binary, arguments, base, values, input_stream=None, save_timeout=45):
    # Docker may itself allocate a terminal. Disable its input echo as well as
    # the child's PTY so rejected password mutations cannot echo before validation.
    outer_attributes = None
    if os.isatty(sys.stdin.fileno()):
        outer_attributes = termios.tcgetattr(sys.stdin.fileno())
        private_attributes = list(outer_attributes)
        private_attributes[3] &= ~(termios.ECHO | termios.ECHONL)
        termios.tcsetattr(sys.stdin.fileno(), termios.TCSANOW, private_attributes)
    master, slave = os.openpty()
    attributes = termios.tcgetattr(slave)
    attributes[3] &= ~(termios.ECHO | termios.ECHONL)
    termios.tcsetattr(slave, termios.TCSANOW, attributes)
    process = subprocess.Popen([str(binary), *arguments], stdin=slave, stdout=slave, stderr=slave,
                               close_fds=True, start_new_session=True)
    os.close(slave)
    cancelled, stopping = threading.Event(), threading.Event()
    writer, state = threading.Lock(), threading.Condition()
    pending = {"waiting": False, "before": None, "saved": False}
    module = values["MODULE_NAME"]
    secrets = [value.encode() for key, value in values.items() if key.endswith("PASSWORD") and value]
    input_stream = input_stream if input_stream is not None else CancellableApplicationInput(sys.stdin.fileno(), cancelled)

    def send(line):
        with writer:
            data = memoryview(line + b"\n")
            while data:
                data = data[os.write(master, data):]

    def publish(line):
        for secret in secrets:
            line = line.replace(secret, b"[REDACTED]")
        sys.stdout.buffer.write(line + b"\n"); sys.stdout.buffer.flush()

    def output():
        buffered, discard = b"", False
        try:
            while True:
                chunk = os.read(master, 16384)
                if not chunk:
                    return
                for part in chunk.splitlines(keepends=True):
                    buffered += part
                    if len(buffered) > 65536:
                        buffered, discard = b"", True
                    if not part.endswith(b"\n"):
                        continue
                    line, buffered = buffered.rstrip(b"\r\n"), b""
                    if discard:
                        discard = False
                        publish(b"NATIVE_NWN_OVERSIZED_LOG_OMITTED")
                        continue
                    clean = re.sub(rb"\x1b\[[0-?]*[ -/]*[@-~]", b"", line)
                    with state:
                        if pending["waiting"] and clean.strip() == b"Server: Save complete":
                            stamp = nwn_save_stamp(base, module)
                            if stamp is not None and stamp != pending["before"]:
                                pending["saved"] = True; state.notify_all()
                    publish(line)
        except (OSError, ValueError) as error:
            if not isinstance(error, OSError) or error.errno not in (errno.EIO, errno.EBADF):
                publish(b"NATIVE_NWN_OUTPUT_FAILED")

    def stop():
        with state:
            if stopping.is_set() or process.poll() is not None:
                return
            stopping.set()
        requested = False
        try:
            with state:
                pending.update(waiting=True, before=nwn_save_stamp(base, module), saved=False)
                send(b"forcesave 2 tyravex")
                state.wait_for(lambda: pending["saved"] or process.poll() is not None, timeout=save_timeout)
                pending["waiting"] = False
                if not pending["saved"]:
                    publish(b"NATIVE_NWN_SAVE_FAILED; normal shutdown withheld")
                    return
            def checkpoint(previous):
                item = json.loads(previous)
                if item != {"schemaVersion": 1, "module": module, "saved": False} and item != {"schemaVersion": 1, "module": module, "saved": True}:
                    raise ValueError("NATIVE_NWN_CHECKPOINT_MISMATCH")
                item["saved"] = True
                return (json.dumps(item, sort_keys=True) + "\n").encode()
            _managed_file(base, [".native-nwn"], "checkpoint.json", checkpoint)
            publish(b"NATIVE_NWN_SAVE_CONFIRMED")
            send(b"quit"); requested = True
        except (OSError, ValueError):
            publish(b"NATIVE_NWN_SAVE_FAILED; normal shutdown withheld")
        finally:
            if not requested:
                stopping.clear()

    def request_stop(_number=None, _frame=None):
        threading.Thread(target=stop, name="nwn-save-stop", daemon=True).start()

    def relay():
        try:
            while not cancelled.is_set():
                raw = input_stream.readline(1026)
                if not raw:
                    cancelled.wait(.05); continue
                if len(raw) > 1025 or not raw.endswith(b"\n"):
                    while raw and not raw.endswith(b"\n") and not cancelled.is_set():
                        raw = input_stream.readline(1026)
                    continue
                line = raw[:-1]
                if not line or any(value < 32 or value >= 127 for value in line):
                    continue
                # The native parser also accepts commas between command tokens.
                command = re.split(rb"[\s,]+", line.strip(), maxsplit=1)[0].lower()
                if command in (b"quit", b"exit", b"saveandexit"):
                    request_stop()
                elif command in (b"save", b"forcesave", b"load", b"module", b"playerpassword", b"dmpassword", b"adminpassword",
                                 b"port", b"maxclients", b"servername", b"autosaveinterval",
                                 b"publicserver", b"servervault"):
                    publish(b"NATIVE_NWN_MANAGED_COMMAND; use the service configuration")
                elif command in (b"status", b"clientinfo", b"kick", b"listbans", b"banip", b"bankey",
                                 b"banname", b"unbanip", b"unbankey", b"unbanname", b"say", b"export",
                                 b"help", b"minlevel", b"maxlevel", b"pauseandplay", b"elc", b"ilr",
                                 b"oneparty", b"difficulty") and not stopping.is_set():
                    # A closed command set also rejects unknown native aliases and leading delimiters.
                    send(line)
                elif not stopping.is_set():
                    publish(b"NATIVE_NWN_COMMAND_NOT_SUPPORTED")
        except (OSError, ValueError):
            return

    previous = {number: signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    reader = threading.Thread(target=output, name="nwn-output", daemon=True)
    input_reader = threading.Thread(target=relay, name="nwn-input", daemon=True)
    try:
        reader.start(); input_reader.start()
        result = process.wait()
        cancelled.set(); input_reader.join(timeout=1); reader.join(timeout=2)
        return result if result >= 0 else 128 - result
    finally:
        cancelled.set()
        with contextlib.suppress(OSError):os.close(master)
        for number, handler in previous.items():signal.signal(number, handler)
        if outer_attributes is not None:
            termios.tcsetattr(sys.stdin.fileno(), termios.TCSANOW, outer_attributes)
