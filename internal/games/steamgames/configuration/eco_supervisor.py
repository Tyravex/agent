"""Redact secret-bearing native output and forward only world-saving SIGTERM on normal stop."""
import contextlib
import signal
import subprocess
import threading
import urllib.parse


def eco_redacted_line(line, values):
    for key in ('SLG_TOKEN','JOIN_PASSWORD'):
        if values.get(key):
            value=values[key]
            for encoded in {value,urllib.parse.quote(value,safe=''),urllib.parse.quote_plus(value,safe='')}:
                line=line.replace(encoded.encode('utf-8'),b'[redacted]')
    return line


def launch_eco(binary, arguments, values):
    settings = eco_settings(values)
    child = None
    requested = threading.Event()
    def stop(_number, _frame):
        requested.set()
        if child is not None:
            with contextlib.suppress(ProcessLookupError):child.send_signal(signal.SIGTERM)
    previous = {number:signal.signal(number,stop) for number in (signal.SIGINT,signal.SIGTERM)}
    try:
        child = subprocess.Popen([str(binary), *eco_arguments(arguments,settings)],
                                 stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
        if requested.is_set():stop(None,None)
        # A bounded whole line prevents a credential spanning separately printed output chunks.
        while True:
            line = child.stdout.readline(65537)
            if not line:break
            if len(line)>65536:
                while line and not line.endswith(b'\n'):line=child.stdout.readline(65537)
                line=b'[native log line omitted: size limit]\n'
            sys.stdout.buffer.write(eco_redacted_line(line,settings));sys.stdout.buffer.flush()
        code = child.wait()
        return code if code>=0 else 128-code
    finally:
        # Do not silently terminate a live, possibly unsaved game by exiting its PID 1 supervisor.
        if child is not None:
            if child.poll() is None:stop(None,None);child.wait()
            child.stdout.close()
        for number,handler in previous.items():signal.signal(number,handler)
