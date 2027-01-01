"""Keep NWN user data private and bind one managed checkpoint to one module identity."""
import configparser
import io
import json
import os
import re
import stat
import tomllib


def nwn_regular_stamp(base, components, filename, maximum, header=None):
    """Use anchored descriptors: a link, FIFO, or success-looking log is never a save."""
    opened = []
    try:
        parent = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        opened.append(parent)
        for component in components:
            parent = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent)
            opened.append(parent)
        descriptor = os.open(filename, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        opened.append(descriptor)
        info = os.fstat(descriptor)
        if (not stat.S_ISREG(info.st_mode) or info.st_size < 1 or info.st_size > maximum
                or (header is not None and os.read(descriptor, len(header)) != header)):
            raise ValueError("NATIVE_NWN_FILE_INVALID")
        return info.st_ino, info.st_mtime_ns, info.st_size
    except FileNotFoundError:
        return None
    finally:
        for descriptor in reversed(opened):
            os.close(descriptor)


def nwn_save_stamp(base, module):
    return nwn_regular_stamp(base, ["user", "saves", "000002 - tyravex"],
                             module + ".sav", 2 * 1024**3, b"MOD V1.0")


def configure_nwn(base, values, port):
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,15}", values["MODULE_NAME"]) is None
            or re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", values["SERVER_NAME"]) is None
            or values["ADVERTISE_ONLINE"] not in ("true", "false")
            or not re.fullmatch(r"[0-9]+", values["MAX_PLAYERS"])
            or not 1 <= int(values["MAX_PLAYERS"]) <= 64
            or not re.fullmatch(r"[0-9]+", values["AUTOSAVE_MINUTES"])
            or not 1 <= int(values["AUTOSAVE_MINUTES"]) <= 60
            or not re.fullmatch(r"[0-9]+", str(port)) or not 1024 <= int(port) <= 65535
            or any(value and re.fullmatch(r"[A-Za-z0-9._~+/-]{12,64}", value) is None
                   for value in (values["JOIN_PASSWORD"], values["DM_PASSWORD"]))):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
    os.umask(0o077)
    # Native aliases otherwise retain stale host paths after a transfer. Every managed alias
    # points inside the persistent user directory; unrelated INI preferences are retained.
    aliases = ["crashreport", "modelcompiler", "cache", "nwsync", "oldservervault", "patch",
               "development", "modules", "saves", "override", "hak", "screenshots", "currentgame",
               "logs", "temp", "tempclient", "localvault", "dmvault", "servervault", "database",
               "portraits", "ambient", "movies", "music", "tlk"]
    for folder in aliases:
        _managed_file(base, ["user", folder], ".tyravex", lambda _old: b"")

    def paths(previous):
        parser = configparser.ConfigParser(interpolation=None, strict=True)
        parser.optionxform = str
        if previous:
            parser.read_string(previous.decode("utf-8-sig"))
        if parser.defaults():
            raise ValueError("NATIVE_NWN_CONFIG_INVALID")
        seen = set()
        for section in list(parser.sections()):
            if section.casefold() in seen or section.strip() != section:
                raise ValueError("NATIVE_NWN_CONFIG_INVALID")
            seen.add(section.casefold())
            if any(any(ord(char) < 32 or 127 <= ord(char) <= 159 for char in item)
                   for key, value in parser[section].items() for item in (key, value)):
                raise ValueError("NATIVE_NWN_CONFIG_INVALID")
            if section.casefold() == "alias":
                parser.remove_section(section)
        parser["Alias"] = {key.upper(): str(base / "user" / key) for key in aliases}
        parser["Alias"]["HD0"] = str(base / "user")
        # The native INI reader does not trim delimiter whitespace: "HD0 =" becomes a
        # different key and causes duplicate aliases when the server saves its settings.
        output = io.StringIO(); parser.write(output, space_around_delimiters=False)
        return output.getvalue().encode()

    _managed_file(base, ["user"], "nwn.ini", paths)
    # Preserve the opaque native identity; never log it or replace it with a new identity.
    for filename in ("cryptographic_secret", "nwnplayer.ini"):
        if nwn_regular_stamp(base, ["user"], filename, 131072) is not None:
            _managed_file(base, ["user"], filename, lambda previous: previous)

    def settings(previous):
        if previous:
            tomllib.loads(previous.decode("utf-8-sig"))
        return previous
    _managed_file(base, ["user"], "settings.tml", settings)
    module = values["MODULE_NAME"]
    selected = {}

    def checkpoint(previous):
        state = json.loads(previous) if previous else {"schemaVersion": 1, "module": module, "saved": False}
        if (type(state) is not dict or set(state) != {"schemaVersion", "module", "saved"}
                or state["schemaVersion"] != 1 or state["module"] != module
                or type(state["saved"]) is not bool):
            raise ValueError("NATIVE_NWN_CHECKPOINT_MISMATCH")
        selected.update(state)
        return (json.dumps(state, sort_keys=True) + "\n").encode()
    _managed_file(base, [".native-nwn"], "checkpoint.json", checkpoint)
    # Slot 0/1 are native quick/auto saves. Slot 2 belongs exclusively to this adapter.
    for entry in (base / "user/saves").iterdir():
        if entry.name.startswith("000002") and entry.name != "000002 - tyravex":
            raise ValueError("NATIVE_NWN_CHECKPOINT_SLOT_IN_USE")
    stamp = nwn_save_stamp(base, module)
    if selected["saved"] != (stamp is not None):
        raise ValueError("NATIVE_NWN_CHECKPOINT_REQUIRES_RECOVERY")
    if stamp is None and nwn_regular_stamp(base, ["user", "modules"], module + ".mod",
                                          512 * 1024**2, b"MOD V1.0") is None:
        raise ValueError("NATIVE_NWN_MODULE_REQUIRED")
    os.environ["HOME"] = str(base / "user")
    return ["-userdirectory", str(base / "user"), *( ["-load", "2"] if stamp else ["-module", module]),
            "-port", str(port), "-servername", values["SERVER_NAME"], "-maxclients", values["MAX_PLAYERS"],
            "-publicserver", "1" if values["ADVERTISE_ONLINE"] == "true" else "0",
            "-autosaveinterval", values["AUTOSAVE_MINUTES"], "-servervault", "1", "-reloadwhenempty", "0",
            "-playerpassword", values["JOIN_PASSWORD"], "-dmpassword", values["DM_PASSWORD"],
            "-adminpassword", "", "-interactive"]
