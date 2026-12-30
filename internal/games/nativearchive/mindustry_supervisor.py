"""Wait for a fresh acknowledged world save before forwarding normal Mindustry exit."""
import contextlib
import os
import re
import signal
import stat
import subprocess
import sys
import threading
import time


def mindustry_save_stamp(directory):
    """Use anchored, no-follow descriptors; a console log alone cannot prove a world was saved."""
    opened = []
    try:
        parent = os.open(directory, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        opened.append(parent)
        for name in ('config', 'saves'):
            parent = os.open(name, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent)
            opened.append(parent)
        file = os.open('tyravex.msav', os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        opened.append(file)
        value = os.fstat(file)
        if not stat.S_ISREG(value.st_mode) or not 1 <= value.st_size <= 256*1024*1024:
            return None
        return value.st_ino, value.st_mtime_ns, value.st_size
    except OSError:
        return None
    finally:
        for descriptor in reversed(opened):
            os.close(descriptor)


def supervise_mindustry(java, arguments, directory, input_stream=None, save_timeout=45):
    process = subprocess.Popen([str(java), *arguments], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                               stderr=subprocess.STDOUT, close_fds=True)
    writer, state = threading.Lock(), threading.Condition()
    stopping = threading.Event()
    pending = {'waiting':False, 'before':None, 'saved':False}
    ansi = re.compile(rb'\x1b\[[0-9;]*m')
    input_stream = input_stream if input_stream is not None else sys.stdin.buffer

    def send(line):
        with writer:
            process.stdin.write(line+b'\n')
            process.stdin.flush()

    def output():
        while raw := process.stdout.readline(65537):
            sys.stdout.buffer.write(raw)
            sys.stdout.buffer.flush()
            plain = ansi.sub(b'', raw).strip()
            with state:
                if (pending['waiting'] and re.fullmatch(rb'\[[^\]\r\n]{1,40}\] \[I\] Saved to config/saves/tyravex\.msav\.', plain)
                        and (stamp := mindustry_save_stamp(directory)) is not None and stamp != pending['before']):
                    pending['saved'] = True
                    state.notify_all()

    def stop():
        with state:
            if stopping.is_set():
                return
            stopping.set()
        try:
            with state:
                pending.update(waiting=True, before=mindustry_save_stamp(directory), saved=False)
                send(b'save tyravex')
                saved = state.wait_for(lambda: pending['saved'] or process.poll() is not None, timeout=save_timeout)
                pending['waiting'] = False
                if not saved or not pending['saved']:
                    print('NATIVE_MINDUSTRY_SAVE_FAILED; normal shutdown withheld', flush=True)
                    return
            print('NATIVE_MINDUSTRY_SAVE_CONFIRMED', flush=True)
            send(b'exit')
        except (BrokenPipeError, OSError):
            print('NATIVE_MINDUSTRY_SAVE_FAILED; application input unavailable', flush=True)
        finally:
            stopping.clear()

    def request_stop(_number=None, _frame=None):
        threading.Thread(target=stop, name='mindustry-save-stop', daemon=True).start()

    def relay():
        try:
            while process.poll() is None:
                raw = input_stream.readline(1026)
                if not raw:
                    time.sleep(.05)
                    continue
                if len(raw) > 1025 or not raw.endswith(b'\n'):
                    while raw and not raw.endswith(b'\n'):
                        raw = input_stream.readline(1026)
                    continue
                line = raw[:-1]
                if not line or any(c < 32 or c == 127 for c in line):
                    continue
                if line.strip() == b'exit':
                    request_stop()
                elif not stopping.is_set():
                    send(line)
        except (BrokenPipeError, OSError):
            return

    previous = {number:signal.signal(number, request_stop) for number in (signal.SIGINT, signal.SIGTERM)}
    try:
        threading.Thread(target=output, name='mindustry-output', daemon=True).start()
        threading.Thread(target=relay, name='mindustry-input', daemon=True).start()
        # Save failure leaves the service running for explicit operator recovery; never implicitly kill it.
        result = process.wait()
        return result if result >= 0 else 128-result
    finally:
        with writer, contextlib.suppress(BrokenPipeError, OSError):
            process.stdin.close()
        for number, handler in previous.items():
            signal.signal(number, handler)
