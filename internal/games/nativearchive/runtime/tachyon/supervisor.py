"""Provide the real console required by System.console(), without a shell or GUI."""
import contextlib
import errno
import os
from pathlib import Path
import pty
import queue
import re
import select
import signal
import subprocess
import sys
import termios
import threading
from stdin_supervisor import CancellableApplicationInput


def listening(port):
    # The reviewed JVM uses IPv4 explicitly; both transports share the allocation.
    for protocol in ('tcp', 'udp'):
        rows=Path('/proc/net/'+protocol).read_text().splitlines()[1:]
        if not any(len(row.split())>3 and row.split()[1].endswith(':'+format(port,'04X'))
                   and row.split()[3] in ('0A','07') for row in rows):
            return False
    return True


def supervise(binary, arguments, port, input_stream=None):
    master,slave=pty.openpty()
    attrs=termios.tcgetattr(slave);attrs[3]&=~termios.ECHO;termios.tcsetattr(slave,termios.TCSANOW,attrs)
    process=subprocess.Popen([str(binary),*arguments],stdin=slave,stdout=slave,stderr=slave,
                             close_fds=True,start_new_session=True)
    os.close(slave)
    os.set_blocking(master,False)
    cancelled,stopping=threading.Event(),threading.Event()
    pending=queue.Queue(maxsize=32)
    stream=input_stream if input_stream is not None else CancellableApplicationInput(sys.stdin.fileno(),cancelled)

    def relay():
        try:
            while not cancelled.is_set():
                raw=stream.readline(1026)
                if not raw:
                    if process.poll() is not None or cancelled.wait(.05):return
                    continue
                if len(raw)>1025 or not raw.endswith(b'\n'):
                    while raw and not raw.endswith(b'\n') and not cancelled.is_set():raw=stream.readline(1026)
                    continue
                line=raw[:-1]
                if not line or any(value<32 or value==127 for value in line):continue
                if line.strip() in (b'/exit',b'exit',b'stop',b'quit'):
                    stopping.set();return
                with contextlib.suppress(queue.Full):pending.put_nowait(line+b'\n')
        except (BrokenPipeError,OSError,ValueError):return

    def request_stop(_number,_frame):
        # Signal handlers never block on a queue, PTY lock or application write.
        stopping.set()

    previous={number:signal.signal(number,request_stop) for number in (signal.SIGINT,signal.SIGTERM)}
    reader=threading.Thread(target=relay,name='tachyon-console-input',daemon=True)
    tail=bytearray();outbound=bytearray();outbound_stop=False
    ready=False;stopped=False;sent_stop=False
    try:
        reader.start()
        while True:
            if not outbound and process.poll() is None:
                if stopping.is_set() and not sent_stop:
                    outbound.extend(b'/exit\n');outbound_stop=True;tail.clear()
                elif not stopping.is_set():
                    with contextlib.suppress(queue.Empty):outbound.extend(pending.get_nowait())
            readable,writable,_=select.select([master],[master] if outbound else [],[],.1)
            if writable:
                try:
                    count=os.write(master,outbound);del outbound[:count]
                except BlockingIOError:pass
                except OSError as error:
                    if error.errno!=errno.EIO:raise
                if not outbound and outbound_stop:sent_stop=True;outbound_stop=False
            if readable:
                try:raw=os.read(master,65536)
                except OSError as error:
                    if error.errno==errno.EIO:raw=b''
                    else:raise
                if not raw:break
                sys.stdout.buffer.write(raw);sys.stdout.buffer.flush()
                tail.extend(raw);del tail[:-8192]
                if b'[Server] SERVER STARTED.' in tail and not ready and listening(port):
                    ready=True;print('TYRAVEX_TACHYON_READY',flush=True)
                stopped=stopped or bool(sent_stop and re.search(rb'(?m)^\[Server\] Game server stopped\r?$',tail))
            elif process.poll() is not None:break
        result=process.wait()
        # Upstream deliberately exits 1 after its ordinary saving shutdown.
        # Normalize only a requested, ready, explicitly confirmed normal stop.
        if result==1 and ready and sent_stop and stopped:
            print('TYRAVEX_TACHYON_STOPPED',flush=True);return 0
        return result if result>=0 else 128-result
    finally:
        cancelled.set();reader.join(timeout=1);os.close(master)
        for number,handler in previous.items():signal.signal(number,handler)
