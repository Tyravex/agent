"""Retain owner INI and defer stop signals during the vendor engine's unsafe initialization."""
import signal
import subprocess
import threading
import time
import sys


def launch_renown(binary, arguments, base):
    # Configuration only: world and account saves are never rolled back.
    components = ["Renown_Combat", "Saved", "Config", "LinuxServer"]
    snapshots = {}
    for filename in ("Game.ini", "Engine.ini", "OnlineSubsystemRedpointEOS.ini"):
        def capture(raw, filename=filename):
            snapshots[filename] = raw
            return raw
        _managed_file(base, components, filename, capture)
    child = subprocess.Popen([str(binary)] + arguments, stdin=subprocess.DEVNULL,
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    ready = threading.Event()
    ready_at = []
    pending = []
    previous = {}
    marker = b"Bringing World /Game/Core/Maps/AlgaraIsle/RSurv-AlgaraIsle_p"
    def relay():
        window = b""
        while True:
            try:
                data = os.read(child.stdout.fileno(), 4096)
            except OSError:
                return
            if not data:
                return
            # Preserve live logs; retain only a bounded marker window in memory.
            os.write(sys.stdout.fileno(), data)
            window = (window + data)[-4096:]
            if not ready.is_set() and marker in window:
                ready_at.append(time.monotonic())
                ready.set()
    reader = threading.Thread(target=relay, daemon=True)
    reader.start()
    def forward(signum, _frame):
        if child.poll() is None and not pending:
            pending.extend([signum, time.monotonic()])
    for signum in (signal.SIGINT, signal.SIGTERM):
        previous[signum] = signal.signal(signum, forward)
    sent = False
    try:
        while child.poll() is None:
            if pending and not sent:
                now = time.monotonic()
                # Early SIGINT can crash the vendor engine. Allow its world to
                # initialize, while keeping the wait inside the 120-second stop budget.
                if (ready.is_set() and now - ready_at[0] >= 5) or now - pending[1] >= 90:
                    child.send_signal(pending[0])
                    sent = True
            time.sleep(0.1)
        code = child.wait()
        reader.join(timeout=2)
        child.stdout.close()
        # Native normal shutdown strips unknown owner sections and comments.
        if code in (0, 130, -signal.SIGINT):
            for filename, raw in snapshots.items():
                _managed_file(base, components, filename, lambda _old, raw=raw: raw)
        return code if code >= 0 else 128 - code
    finally:
        for signum, handler in previous.items():
            signal.signal(signum, handler)
