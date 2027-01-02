"""Report readiness after the original world and assigned listener; preserve real process results."""
import os
from pathlib import Path
import queue
import signal
import subprocess
import sys
import threading


def listening(port):
    suffix=':'+format(port,'04X')
    for proto in ['tcp','tcp6']:
        for row in Path('/proc/net/'+proto).read_text().splitlines()[1:]:
            fields=row.split()
            if len(fields)>3 and fields[1].endswith(suffix) and fields[3]=='0A':return True
    return False


def supervise(binary,port,world):
    process=subprocess.Popen([str(binary),'-batchmode','-nographics','-noaudio','-logFile','-'],
                             stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    stopping=threading.Event();cancelled=threading.Event();chunks=queue.Queue(maxsize=32)
    def request_stop(_number,_frame):stopping.set()
    def read():
        try:
            while not cancelled.is_set():
                raw=process.stdout.read1(16384)
                if not raw:return
                while not cancelled.is_set():
                    try:chunks.put(raw,timeout=.1);break
                    except queue.Full:continue
        finally:
            while not cancelled.is_set():
                try:chunks.put(None,timeout=.1);break
                except queue.Full:continue
    previous={number:signal.signal(number,request_stop) for number in [signal.SIGINT,signal.SIGTERM]}
    reader=threading.Thread(target=read,name='solace-native-output',daemon=True);reader.start()
    tail=bytearray();ready=False;sent=False;started=False;loaded=False
    try:
        while True:
            if stopping.is_set() and not sent and process.poll() is None:
                process.send_signal(signal.SIGINT);sent=True
            try:raw=chunks.get(timeout=.1)
            except queue.Empty:continue
            if raw is None:break
            sys.stdout.buffer.write(raw);sys.stdout.buffer.flush();tail.extend(raw);del tail[:-32768]
            started=started or b'Dedicated server started' in tail
            loaded=loaded or ('World loaded. Name: '+world).encode() in tail
            if not ready and not stopping.is_set() and process.poll() is None and started and loaded and listening(port):
                ready=True;print('TYRAVEX_SOLACE_READY',flush=True)
        result=process.wait()
        return result if result>=0 else 128-result
    finally:
        cancelled.set();reader.join(timeout=1)
        for number,handler in previous.items():signal.signal(number,handler)
