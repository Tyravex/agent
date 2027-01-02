"""Translate application input and signals into the stock private console protocol."""
import contextlib
from pathlib import Path
import signal
import subprocess
import sys
import threading
import time
from econ import EconChannel
from stdin_supervisor import CancellableApplicationInput

def bound_udp(port):
    raw=Path('/proc/net/udp').read_bytes()
    if len(raw)>131072:raise OSError('TEE_NETWORK_STATE_TOO_LARGE')
    rows=raw.decode('ascii').splitlines()[1:]
    return any(len(row.split())>=2 and row.split()[1].endswith(':'+format(port,'04X')) for row in rows)

def supervise(binary,args,port,credential,input_stream=None):
    process=subprocess.Popen([binary,*args],stdin=subprocess.DEVNULL,close_fds=True)
    cancelled=threading.Event();stopping=threading.Event();channel=None;reader=None
    stream=input_stream if input_stream is not None else CancellableApplicationInput(sys.stdin.fileno(),cancelled)
    def request_stop(_number=None,_frame=None):
        stopping.set();cancelled.set()
        if channel is not None:
            with contextlib.suppress(OSError):channel.send(b'shutdown',managed_stop=True)
    previous={number:signal.signal(number,request_stop) for number in (signal.SIGINT,signal.SIGTERM)}
    try:
        deadline=time.monotonic()+30
        while process.poll() is None and time.monotonic()<deadline:
            candidate=EconChannel(port,credential)
            try:
                candidate.connect()
                if not bound_udp(port):raise OSError('TEE_ASSIGNED_PORT_NOT_BOUND')
                channel=candidate;break
            except OSError:
                candidate.close();time.sleep(.1)
        if channel is None:
            if process.poll() is None:process.terminate()
            with contextlib.suppress(subprocess.TimeoutExpired):process.wait(timeout=5)
            print('NATIVE_TEEWORLDS_READINESS_FAILED',flush=True)
            return 1
        if stopping.is_set():request_stop()
        else:print('TYRAVEX_TEEWORLDS_READY',flush=True)
        def relay():
            while not cancelled.is_set() and process.poll() is None:
                try:raw=stream.readline(1026)
                except (OSError,ValueError):return
                if not raw:
                    cancelled.wait(.05);continue
                if len(raw)>1025 or not raw.endswith(b'\n'):
                    while raw and not raw.endswith(b'\n') and not cancelled.is_set():raw=stream.readline(1026)
                    continue
                line=raw[:-1]
                try:channel.send(line)
                except ValueError:
                    print('NATIVE_TEEWORLDS_CONSOLE_COMMAND_REJECTED',flush=True);continue
                except OSError:
                    print('NATIVE_TEEWORLDS_CONSOLE_UNAVAILABLE',flush=True);return
                if line.strip()==b'shutdown':cancelled.set();return
        reader=threading.Thread(target=relay,name='teeworlds-application-input',daemon=True);reader.start()
        result=process.wait()
        return result if result>=0 else 128-result
    finally:
        cancelled.set()
        if reader is not None:reader.join(timeout=1)
        if channel is not None:channel.close()
        if process.poll() is None:
            process.terminate()
            try:process.wait(timeout=5)
            except subprocess.TimeoutExpired:process.kill();process.wait(timeout=5)
        for number,handler in previous.items():signal.signal(number,handler)
