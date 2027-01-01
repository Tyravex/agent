"""Keep LAC owner settings while enforcing allocation and private operator credentials."""
import os
import re
import secrets


def configure_lac_online(base, values, port):
    maps = {"City", "Garage", "RagdollParty", "TrainFacility", "ZombieSurvival", "NewTerrainRamps", "Island", "CarSoccer"}
    safe_password = re.compile(r"[A-Za-z0-9._~+/-]{16,64}")
    join_password = re.compile(r"[A-Za-z0-9._~+/-]{12,64}")
    if (values["STARTUP_MAP"] not in maps
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65535
            or re.fullmatch(r"[0-9]+", values["MAX_PLAYERS"]) is None or not 1 <= int(values["MAX_PLAYERS"]) <= 16
            or values["ADVERTISE_ONLINE"] not in ("true", "false")
            or (values["ADMIN_CODE"] and re.fullmatch(r"[0-9]{12,16}", values["ADMIN_CODE"]) is None)
            or (values["JOIN_PASSWORD"] and join_password.fullmatch(values["JOIN_PASSWORD"]) is None)
            or re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,31}", values["RP_USERNAME"]) is None
            or (values["RP_PASSWORD"] and safe_password.fullmatch(values["RP_PASSWORD"]) is None)):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")

    def update(previous):
        text = previous.decode("utf-8-sig").replace("\r\n", "\n")
        if any(ord(char) < 32 and char not in ("\n", "\t") or ord(char) in (127, 133, 0x2028, 0x2029) for char in text):
            raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
        sections, seen_sections, entries = [], set(), {}
        preamble = []
        current = None
        for line in text.split("\n"):
            stripped = line.strip()
            if not stripped or stripped.startswith("#"):
                (current["lines"] if current else preamble).append(line)
                continue
            match = re.fullmatch(r"\(([A-Za-z][A-Za-z -]{0,39})\)", stripped)
            if match:
                folded = match[1].casefold()
                if folded in seen_sections:
                    raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
                seen_sections.add(folded)
                current = {"name": match[1], "key": folded, "lines": []}
                sections.append(current)
                continue
            key, separator, value = stripped.partition("=")
            key, value = key.strip(), value.strip()
            folded = key.casefold()
            # Upstream looks up key names globally. A duplicate in another section
            # must not provide a second port/password value after our managed line.
            if (not current or not separator or re.fullmatch(r"[A-Za-z][A-Za-z0-9 -]{0,63}", key) is None
                    or folded in entries or len(value.encode()) > 1024):
                raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
            entries[folded] = {"value": value, "section": current["key"], "index": len(current["lines"])}
            current["lines"].append(line)

        def private_value(key, explicit, pattern, generate, placeholders):
            value = explicit or entries.get(key, {}).get("value", "")
            if not value or value in placeholders:
                value = generate()
            if pattern.fullmatch(value) is None:
                raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
            return value

        admin = private_value("admin code", values["ADMIN_CODE"], re.compile(r"[0-9]{12,16}"),
                              lambda: secrets.choice("123456789") + "".join(secrets.choice("0123456789") for _ in range(15)),
                              {"0", "YOUR-NUM-CODE"})
        rp_password = private_value("password", values["RP_PASSWORD"], safe_password, lambda: secrets.token_hex(24), {"0"})
        managed = {
            "Moderator": {"admin code": admin, "lock down": "true"},
            "Basic": {"restart timer": "never", "max players": values["MAX_PLAYERS"],
                      "map name": values["STARTUP_MAP"], "starting port": port},
            "Server List": {"share to community": values["ADVERTISE_ONLINE"],
                            "server password": values["JOIN_PASSWORD"] or "none"},
            "Roleplay": {"username": values["RP_USERNAME"], "password": rp_password},
            "Anti-Cheat": {"anti-cheat": "enabled"},
        }
        defaults = {"Moderator": {"real world time": "false"},
                    "Server List": {"server language": "English"},
                    "Roleplay": {"delete inactive days": "90"},
                    "Anti-Cheat": {"ban days": "90"}}
        by_name = {section["key"]: section for section in sections}
        for section_name, settings in managed.items():
            folded = section_name.casefold()
            if folded not in by_name:
                section = {"name": section_name, "key": folded, "lines": []}
                sections.append(section)
                by_name[folded] = section
            section = by_name[folded]
            for key, value in defaults.get(section_name, {}).items():
                if key not in entries:
                    settings[key] = value
            for key, value in settings.items():
                if key in entries:
                    item = entries[key]
                    if item["section"] != folded:
                        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
                    section["lines"][item["index"]] = key + "=" + value
                else:
                    section["lines"].append(key + "=" + value)
        lines = preamble
        for section in sections:
            lines.extend(["(" + section["name"] + ")", *section["lines"]])
        return ("\n".join(lines).rstrip() + "\n").encode()

    # Unity uses HOME/XDG for settings and account state; keep all of it in the
    # service's protected persistent volume and expose no configuration via argv.
    os.umask(0o077)
    _managed_file(base, [".config", "unity3d", "MA", "LAC"], "ServerConfig.txt", update)
    os.environ["HOME"] = str(base)
    os.environ["XDG_CONFIG_HOME"] = str(base / ".config")
