"""Reapply managed endpoints/secrets while preserving other owner INI preferences and park data."""
import configparser
import io
import os
import re
import stat


def configure_openrct2(base, values, port):
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", values["SERVER_NAME"]) is None
            or values["ADVERTISE_ONLINE"] not in ("true", "false")
            or values["PAUSE_EMPTY"] not in ("true", "false")
            or not re.fullmatch(r"[0-9]+", values["MAX_PLAYERS"])
            or not 1 <= int(values["MAX_PLAYERS"]) <= 16
            or (values["JOIN_PASSWORD"] and
                re.fullmatch(r"[A-Za-z0-9._~+/-]{12,64}", values["JOIN_PASSWORD"]) is None)):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")

    def transform(previous):
        parser = configparser.ConfigParser(interpolation=None, strict=True, delimiters=("=",))
        if previous:
            parser.read_string(previous.decode("utf-8-sig"))
        if parser.defaults():
            raise ValueError("NATIVE_OPENRCT2_CONFIG_INVALID")
        # Upstream INI sections are case-insensitive and do not support Python-style continuations.
        # Reject ambiguous duplicates/multiline values before preserving unrelated owner options.
        sections = set()
        for section in list(parser.sections()):
            folded = section.lower()
            if (section != section.strip() or re.fullmatch(r"[A-Za-z0-9_ .-]{1,64}", section) is None
                    or folded in sections):
                raise ValueError("NATIVE_OPENRCT2_CONFIG_INVALID")
            sections.add(folded)
            for value in parser[section].values():
                if "\n" in value or "\r" in value or "\0" in value:
                    raise ValueError("NATIVE_OPENRCT2_CONFIG_INVALID")
            if folded in ("network", "general", "sound") and folded != section:
                entries = dict(parser[section])
                parser.remove_section(section)
                parser[folded] = entries
        for section in ("network", "general", "sound"):
            if not parser.has_section(section):
                parser.add_section(section)
        network = parser["network"]
        network.update({
            "default_port": port, "listen_address": '"0.0.0.0"',
            "default_password": '"' + values["JOIN_PASSWORD"] + '"',
            "server_name": '"' + values["SERVER_NAME"] + '"',
            "maxplayers": values["MAX_PLAYERS"], "advertise": values["ADVERTISE_ONLINE"],
            "pause_server_if_no_clients": values["PAUSE_EMPTY"]})
        network.setdefault("player_name", '"Tyravex"')
        network.setdefault("known_keys_only", "false")
        network.setdefault("log_chat", "false")
        network.setdefault("log_server_actions", "false")
        parser["general"]["confirmation_prompt"] = "false"
        parser["general"].setdefault("autosave", "1")
        parser["general"].setdefault("autosave_amount", "5")
        parser["sound"]["master_sound"] = "false"
        parser["sound"]["ride_music"] = "false"
        output = io.StringIO()
        parser.write(output)
        return output.getvalue().encode()

    _managed_file(base, ["userdata"], "config.ini", transform)
    _managed_file(base, ["userdata", "save"], ".tyravex-managed", lambda _old: b"")
    # A corrupt/unsafe existing park is an error, never a request to replace the user's world.
    opened = []
    try:
        parent = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        opened.append(parent)
        for part in ("userdata", "save"):
            parent = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=parent)
            opened.append(parent)
        selected = "managed.park"
        try:
            file = os.open(selected, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        except FileNotFoundError:
            selected = "seed.sv6"
            file = os.open(selected, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=parent)
        opened.append(file)
        info = os.fstat(file)
        if not stat.S_ISREG(info.st_mode) or not 1 <= info.st_size <= 64 * 1024**2:
            raise ValueError("NATIVE_OPENRCT2_PARK_INVALID")
    finally:
        for descriptor in reversed(opened):
            os.close(descriptor)
    os.umask(0o077)
    os.environ["HOME"] = str(base / "userdata")
    return "userdata/save/" + selected
