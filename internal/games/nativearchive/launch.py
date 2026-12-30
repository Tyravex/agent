"""Expand compiled arguments and replace this process; never evaluate shell or archive scripts."""
import json
import os
from pathlib import Path
import re
import sys


def launch(recipe):
    base = Path("/app/project").resolve(strict=True)
    binary = (base / recipe["binary"]).resolve(strict=True)
    directory = (base / recipe["directory"]).resolve(strict=True)
    if not binary.is_relative_to(base) or not directory.is_relative_to(base) or not binary.is_file() or not directory.is_dir():
        raise ValueError("NATIVE_GAME_PATH_INVALID")
    port = os.environ.get("TYRAVEX_GAME_HOST_PORT", "")
    if not re.fullmatch(r"[0-9]+", port) or not 1024 <= int(port) <= 65534:
        raise ValueError("NATIVE_GAME_PORT_INVALID")
    key=os.environ.get("SERVER_KEY", "")
    lan=os.environ.get("LAN_ONLY", "true")
    if lan not in ("true","false") or (key and not re.fullmatch(r"[0-9a-f]{64}", key)) or (lan=="false" and not key):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
    # Private launch parameters keep the owner's authentication key out of Docker arguments and console output.
    _managed_file(base.parent,[".native-assaultcube"],"params.cfg",lambda _old: (("-Y"+key+"\n") if key else "").encode())
    replacements = {"game": port,"master":"localhost" if lan=="true" else "ms.cubers.net"}
    for field in recipe["variables"]:
        value = os.environ.get(field["name"], field["default"])
        if len(value.encode()) > field["maxBytes"] or any(char in value for char in "\r\n\0"):
            raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
        if "min" in field or "max" in field:
            if not re.fullmatch(r"[0-9]+", value) or not field.get("min", 0) <= int(value) <= field.get("max", 2147483647):
                raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
        if "choices" in field and value not in field["choices"]:
            raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
        replacements[field["name"]] = value
    # One regex pass prevents placeholder-like user text from being expanded a second time.
    arguments = [re.sub(r"\{([A-Z_]+|game|master)\}", lambda match: replacements[match[1]], argument) for argument in recipe["args"]]
    os.chdir(directory)
    os.execv(binary, [str(binary), *arguments])


if __name__ == "__main__":
    try:
        launch(json.loads(sys.argv[1]))
    except Exception:
        print("NATIVE_GAME_START_FAILED", file=sys.stderr)
        raise SystemExit(1)
