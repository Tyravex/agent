"""Preserve owner INI data and restore files removed by native shutdown."""
import re


def configure_longvinter(recipe, base):
    name = os.environ.get("SERVER_NAME", "Tyravex Longvinter")
    port, slots = os.environ.get("TYRAVEX_GAME_HOST_PORT", ""), os.environ.get("MAX_PLAYERS", "8")
    secret = os.environ.get("JOIN_PASSWORD", "")
    mode, administrator = os.environ.get("SERVER_MODE", "pve"), os.environ.get("ADMIN_EOS_ID", "")
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", name) is None
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65535
            or re.fullmatch(r"[0-9]+", slots) is None or not 1 <= int(slots) <= 16
            or (secret and re.fullmatch(r"[A-Za-z0-9]{12,64}", secret) is None)
            or (administrator and re.fullmatch(r"[a-fA-F0-9]{32}", administrator) is None)
            or mode not in ("pvp", "pve", "coop")):
        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")

    os.umask(0o077)
    components = ["Longvinter", "Saved", "Config", "LinuxServer"]
    private = [".tyravex-longvinter"]

    def captured_file(parts, filename):
        state = {}
        def capture(raw):
            state["raw"] = raw
            return raw
        _managed_file(base, parts, filename, capture)
        return state["raw"]

    # Native shutdown can remove Engine.ini. Keep its vendor/owner bytes private
    # in this service rather than embedding distributed integration data in code.
    engine_backup = captured_file(private, "Engine.ini.backup")
    engine = {}
    def restore_engine(raw):
        selected = raw or engine_backup
        if not selected:
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        # Decode to reject corrupted settings, but retain the exact owner's bytes.
        text = selected.decode("utf-8-sig")
        if "\0" in text:
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        engine["raw"] = selected
        return selected
    _managed_file(base, components, "Engine.ini", restore_engine)
    _managed_file(base, private, "Engine.ini.backup", lambda _raw: engine["raw"])

    # Game.ini.backup is the native persistence source after normal shutdown.
    previous_backup = captured_file(components, "Game.ini.backup")
    current = {}
    gi = "/Game/Blueprints/Server/GI_AdvancedSessions.GI_AdvancedSessions_C"
    gm = "/Game/Blueprints/Server/GM_Longvinter.GM_Longvinter_C"
    managed = {
        gi.casefold(): {"ServerName": name, "MaxPlayers": slots, "Password": secret,
                       "CoopPlay": "true" if mode == "coop" else "false"},
        gm.casefold(): {"PVP": "true" if mode == "pvp" else "false",
                       "AdminSteamID": administrator.lower(), "RestartTime24h": "-1"},
    }
    key_sections = {key.casefold(): section for section, keys in managed.items() for key in keys}

    def configure(raw):
        text = (raw or previous_backup).decode("utf-8-sig")
        if any(ord(c) < 32 and c not in "\r\n\t" for c in text) or "\x7f" in text:
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        output, seen_sections, seen_keys = [], set(), set()
        section = None
        def finish():
            if section in managed:
                output.extend(key + "=" + value for key, value in managed[section].items())
        for line in text.splitlines():
            stripped = line.strip()
            match = re.fullmatch(r"\[([^\[\]]+)\]", stripped)
            if match:
                finish()
                section = match.group(1).casefold()
                if section in managed:
                    if section in seen_sections:
                        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
                    seen_sections.add(section)
                output.append(line)
                continue
            if section in managed and not stripped:
                continue
            if stripped.startswith("["):
                raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
            if stripped and not stripped.startswith((";", "#")) and "=" in stripped:
                key = stripped.split("=", 1)[0].strip().casefold()
                if key in key_sections:
                    if section != key_sections[key] or key in seen_keys:
                        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
                    seen_keys.add(key)
                    continue
            # Unreal array directives and unrelated owner rules remain unchanged.
            output.append(line)
        finish()
        for canonical in (gi, gm):
            section = canonical.casefold()
            if section not in seen_sections:
                output.append("[" + canonical + "]")
                output.extend(key + "=" + value for key, value in managed[section].items())
        data = ("\n".join(output).rstrip() + "\n").encode()
        current["raw"] = data
        return data

    _managed_file(base, components, "Game.ini", configure)
    _managed_file(base, components, "Game.ini.backup", lambda _raw: current["raw"])
