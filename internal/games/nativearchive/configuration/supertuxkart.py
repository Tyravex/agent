"""Delegate to the fixed, root-owned STK module; never an owner-selected script."""
def launch_supertuxkart(base, values, port):
    binary = "/usr/bin/python3"
    os.execv(binary, [binary, "-B", "/opt/tyravex/supertuxkart/control/launch.py"])
