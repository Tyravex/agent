"""Delegate to the reviewed immutable launcher, never an owner-selected script."""
def launch_teeworlds(base, values, port):
    binary = "/usr/bin/python3"
    os.execv(binary, [binary, "-B", "/opt/tyravex/teeworlds/control/launch.py"])
