"""Reapply managed endpoints and secure ClassiCube defaults without replacing owner maps."""
import os
import re
import stat


def configure_mcgalaxy(base, values, port):
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,47}", values["SERVER_NAME"]) is None
            or re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,31}", values["WORLD_NAME"]) is None
            or values["ADVERTISE_ONLINE"] not in ("true", "false")
            or values["USE_WHITELIST"] not in ("true", "false")
            or not re.fullmatch(r"[0-9]+", values["MAX_PLAYERS"])
            or not 1 <= int(values["MAX_PLAYERS"]) <= 32):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
    managed = {
        "server-name": values["SERVER_NAME"], "max-players": values["MAX_PLAYERS"],
        "max-guests": values["MAX_PLAYERS"], "port": port, "listen-ip": "0.0.0.0",
        "main-name": values["WORLD_NAME"], "public": values["ADVERTISE_ONLINE"],
        "use-whitelist": values["USE_WHITELIST"], "verify-names": "true", "verify-lan-ips": "true",
        "HeartbeatURL": "https://www.classicube.net/heartbeat.jsp",
        "support-web-client": "false", "allow-ip-forwarding": "false", "check-updates": "false",
        "restart-on-error": "false", "UseMySQL": "false", "irc": "false",
        "software-staff-prefixes": "false", "classicube-account-plus": "false", "autoload": "false",
    }

    def transform(previous):
        entries, comments = {}, []
        for line in previous.decode("utf-8-sig").splitlines():
            if not line.strip() or line.lstrip().startswith(("#", "//")):
                comments.append(line)
                continue
            key, separator, value = line.partition("=")
            key, value = key.strip(), value.strip()
            folded = key.casefold()
            if (not separator or re.fullmatch(r"[A-Za-z0-9._-]{1,80}", key) is None
                    or folded in entries or any(ord(c) < 32 or ord(c) == 127 for c in value)):
                raise ValueError("NATIVE_MCGALAXY_CONFIG_INVALID")
            entries[folded] = (key, value)
        # Native self-updates would replace the reviewed runtime; restarts belong to the panel.
        disabled = entries.get("disabled-commands", ("", ""))[1].split(",")
        managed["disabled-commands"] = ",".join(sorted(set(x.strip() for x in disabled if x.strip()) | {"Update", "Restart"}))
        for key, value in managed.items():
            entries[key.casefold()] = (key, value)
        return ("\n".join(comments + [key + " = " + value for key, value in entries.values()]) + "\n").encode()

    _managed_file(base, ["properties"], "server.properties", transform)
    # Upstream generates a new main map when loading fails. Validate an existing
    # managed map first so corruption cannot silently turn into replacement data.
    opened = []
    try:
        parent = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        opened.append(parent)
        try:
            levels = os.open("levels", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent)
        except FileNotFoundError:
            return
        opened.append(levels)
        try:
            file = os.open(values["WORLD_NAME"] + ".lvl", os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=levels)
        except FileNotFoundError:
            return
        opened.append(file)
        info = os.fstat(file)
        if not stat.S_ISREG(info.st_mode) or not 1 <= info.st_size <= 64 * 1024**2:
            raise ValueError("NATIVE_MCGALAXY_LEVEL_INVALID")
        with os.fdopen(os.dup(file), "rb") as stream:
            validate_mcgalaxy_level(stream)
    finally:
        for descriptor in reversed(opened):
            os.close(descriptor)
