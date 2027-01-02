"""Use the stock authenticated loopback console; credentials never become argv/logs."""
import contextlib
import re
import socket
import threading
import time

class EconChannel:
    def __init__(self,port,credential):
        if type(port) is not int or not 1024<=port<=65535 or not isinstance(credential,str) or re.fullmatch(r'[a-f0-9]{30}',credential) is None:
            raise ValueError('TEE_PRIVATE_CONSOLE_CONFIGURATION_INVALID')
        self.port,self.credential=port,credential
        self.connection=None;self.cancelled=threading.Event();self.lock=threading.RLock();self.reader=None

    def _until(self,marker,limit=16384):
        data=bytearray();deadline=time.monotonic()+3
        while marker not in data:
            if len(data)>=limit or time.monotonic()>deadline:raise OSError('TEE_PRIVATE_CONSOLE_HANDSHAKE_FAILED')
            chunk=self.connection.recv(min(4096,limit-len(data)))
            if not chunk:raise OSError('TEE_PRIVATE_CONSOLE_CLOSED')
            data.extend(chunk)

    def connect(self):
        try:
            self.connection=socket.create_connection(('127.0.0.1',self.port),timeout=1)
            self.connection.settimeout(1)
            self._until(b'Enter password:')
            self.connection.sendall(self.credential.encode('ascii')+b'\n')
            self._until(b'Authentication successful.')
            self.connection.settimeout(.25)
        except Exception:
            self.close();raise
        self.reader=threading.Thread(target=self._drain,name='private-econ-output',daemon=True)
        self.reader.start()

    def _drain(self):
        # Console::Print already writes application output to stdout. Drain the
        # duplicate ECON copy so it neither fills a socket nor duplicates logs.
        while not self.cancelled.is_set():
            try:
                if not self.connection.recv(4096):break
            except socket.timeout:continue
            except OSError:break
        self.cancelled.set()

    def send(self,line,managed_stop=False):
        if not isinstance(line,bytes) or not 1<=len(line)<=1024 or any(c<32 or c==127 for c in line):
            raise ValueError('TEE_CONSOLE_COMMAND_INVALID')
        if managed_stop and line!=b'shutdown':raise ValueError('TEE_CONSOLE_COMMAND_INVALID')
        if not managed_stop and re.search(rb'\b(?:password|ec_[a-z0-9_]*|sv_rcon_[a-z0-9_]*|sv_map[a-z0-9_]*|sv_register|change_map|add_path|sv_port|sv_external_port|bindaddr|logfile|exec)\b',line.lower()):
            raise ValueError('TEE_CONSOLE_MANAGED_SETTING')
        with self.lock:
            if self.connection is None or self.cancelled.is_set():raise OSError('TEE_PRIVATE_CONSOLE_UNAVAILABLE')
            self.connection.sendall(line+b'\n')

    def close(self):
        self.cancelled.set()
        if self.connection is not None:
            with contextlib.suppress(OSError):self.connection.shutdown(socket.SHUT_RDWR)
            self.connection.close()
        if self.reader is not None and self.reader is not threading.current_thread():self.reader.join(timeout=1)
