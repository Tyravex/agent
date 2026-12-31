"""Own a real application PTY and require a fresh acknowledged park save before quit."""
import contextlib
import errno
import fcntl
import os
import re
import select
import signal
import stat
import struct
import subprocess
import sys
import termios
import threading
import time


def openrct2_save_stamp(directory):
    """Anchor every component: neither a symlink nor a success-looking log proves a save."""
    opened = []
    try:
        parent = os.open(directory, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        opened.append(parent)
        for component in ("userdata", "save"):
            parent = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent)
            opened.append(parent)
        file = os.open("managed.park", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        opened.append(file)
        value = os.fstat(file)
        if not stat.S_ISREG(value.st_mode) or not 1 <= value.st_size <= 64 * 1024**2:
            return None
        return value.st_ino, value.st_mtime_ns, value.st_size
    except OSError:
        return None
    finally:
        for descriptor in reversed(opened):
            os.close(descriptor)


def supervise_openrct2(binary, arguments, directory, input_stream=None, save_timeout=45):
    master, slave = os.openpty()
    # Linenoise requires a real terminal and known columns; TERM=dumb can hold stdio at exit.
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 24, 100, 0, 0))
    attributes = termios.tcgetattr(slave)
    attributes[3] &= ~termios.ECHO
    termios.tcsetattr(slave, termios.TCSANOW, attributes)
    environment = dict(os.environ, TERM="xterm")
    environment.pop("OPENRCT2_NO_REPL", None)
    process = subprocess.Popen([str(binary), *arguments], stdin=slave, stdout=slave, stderr=slave,
                               close_fds=True, start_new_session=True, env=environment)
    os.close(slave)
    writer, state = threading.Lock(), threading.Condition()
    stopping = threading.Event()
    pending = {"waiting": False, "before": None, "saved": False}
    input_stream = input_stream if input_stream is not None else sys.stdin.buffer
    ansi = re.compile(rb"\x1b\[[0-?]*[ -/]*[@-~]")
    receipt = b"VERBOSE: Saved to " + str(directory / "userdata/save/managed.park").encode()

    def send(line):
        # Docker input is newline-delimited. The application terminal expects carriage return.
        with writer:
            data = memoryview(line + b"\r")
            while data:
                written = os.write(master, data)
                data = data[written:]

    def output():
        buffered = b""
        try:
            while True:
                chunk = os.read(master, 16384)
                if not chunk:
                    return
                sys.stdout.buffer.write(chunk)
                sys.stdout.buffer.flush()
                buffered += chunk
                while b"\n" in buffered:
                    line, buffered = buffered.split(b"\n", 1)
                    line = ansi.sub(b"", line).strip(b"\r")
                    with state:
                        if (pending["waiting"] and line == receipt
                                and (stamp := openrct2_save_stamp(directory)) is not None
                                and stamp != pending["before"]):
                            pending["saved"] = True
                            state.notify_all()
                if len(buffered) > 65536:
                    buffered = b""
        except OSError as error:
            if error.errno not in (errno.EIO, errno.EBADF):
                raise

    def stop():
        with state:
            if stopping.is_set() or process.poll() is not None:
                return
            stopping.set()
        shutdown_requested = False
        try:
            with state:
                pending.update(waiting=True, before=openrct2_save_stamp(directory), saved=False)
                send(b"save_park managed")
                state.wait_for(lambda: pending["saved"] or process.poll() is not None, timeout=save_timeout)
                pending["waiting"] = False
                if not pending["saved"]:
                    print("NATIVE_OPENRCT2_SAVE_FAILED; normal shutdown withheld", flush=True)
                    return
            print("NATIVE_OPENRCT2_SAVE_CONFIRMED", flush=True)
            send(b"quit")
            shutdown_requested = True
        except OSError:
            print("NATIVE_OPENRCT2_SAVE_FAILED; application input unavailable", flush=True)
        finally:
            if not shutdown_requested:
                stopping.clear()

    def request_stop(_number=None, _frame=None):
        threading.Thread(target=stop, name="openrct2-save-stop", daemon=True).start()

    def relay():
        try:
            buffered, discard = b"", False
            descriptor = input_stream.fileno()
            while process.poll() is None:
                if not select.select([descriptor], [], [], .2)[0]:
                    continue
                # Raw descriptors avoid a daemon holding BufferedReader's lock during Python finalization.
                chunk = os.read(descriptor, 4096)
                if not chunk:
                    time.sleep(.05)
                    continue
                buffered += chunk
                while b"\n" in buffered:
                    line, buffered = buffered.split(b"\n", 1)
                    if discard:
                        discard = False
                        continue
                    if len(line)>1024 or not line or any(c<32 or c==127 for c in line):
                        continue
                    if line.strip().lower() in (b"quit", b"exit", b"close"):
                        request_stop()
                    elif not stopping.is_set():
                        send(line)
                if len(buffered)>1024:
                    buffered, discard = b"", True
        except OSError:
            return

    previous = {number: signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    reader = threading.Thread(target=output, name="openrct2-output", daemon=True)
    input_reader = threading.Thread(target=relay, name="openrct2-input", daemon=True)
    try:
        reader.start()
        input_reader.start()
        result = process.wait()
        input_reader.join(timeout=1)
        reader.join(timeout=2)
        return result if result >= 0 else 128 - result
    finally:
        with contextlib.suppress(OSError):
            os.close(master)
        for number, handler in previous.items():
            signal.signal(number, handler)
