"""Keep owner missions/staff settings while enforcing private allocated server configuration."""
import json
import re


def configure_nuclear_option(recipe, base):
    name = os.environ.get("SERVER_NAME", "Tyravex Nuclear Option")
    port = os.environ.get("TYRAVEX_GAME_HOST_PORT", "")
    slots, fps = os.environ.get("MAX_PLAYERS", "8"), os.environ.get("FPS_LIMIT", "30")
    secret, advertise = os.environ.get("JOIN_PASSWORD", ""), os.environ.get("ADVERTISE_ONLINE", "false")
    if (not name.strip() or len(name.encode()) > 64
            or any(ord(c) < 32 or ord(c) in (127, 133, 0x2028, 0x2029) for c in name)
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65534
            or re.fullmatch(r"[0-9]+", slots) is None or not 1 <= int(slots) <= 16
            or re.fullmatch(r"[0-9]+", fps) is None or not 10 <= int(fps) <= 60
            or (secret and re.fullmatch(r"[A-Za-z0-9._~+/-]{12,64}", secret) is None)
            or advertise not in ("true", "false")):
        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")

    def directory(components):
        descriptor = os.open(base, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
        try:
            for component in components:
                try:
                    os.mkdir(component, mode=0o700, dir_fd=descriptor)
                except FileExistsError:
                    pass
                child = os.open(component, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=descriptor)
                os.close(descriptor)
                descriptor = child
        finally:
            os.close(descriptor)
        return str(base.joinpath(*components))

    def pairs(items):
        result, seen = {}, set()
        for key, value in items:
            if key.casefold() in seen:
                raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
            seen.add(key.casefold())
            result[key] = value
        return result

    os.umask(0o077)
    missions = directory(("missions",))
    telemetry = directory(("telemetry",))
    os.environ["XDG_CONFIG_HOME"] = directory((".config",))
    os.environ["XDG_DATA_HOME"] = directory((".local", "share"))

    def update(previous):
        data = json.loads(previous.decode("utf-8-sig"), object_pairs_hook=pairs,
                          parse_constant=lambda _value: (_ for _ in ()).throw(ValueError("invalid number"))) if previous else {}
        if not isinstance(data, dict):
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        # The CLI references this private file; no joining credential enters argv.
        managed = {"ServerName": name, "MaxPlayers": int(slots), "Password": secret,
                   "Hidden": advertise != "true", "Port": {"IsOverride": True, "Value": int(port)},
                   "QueryPort": {"IsOverride": True, "Value": int(port) + 1},
                   "MissionDirectory": missions, "TacviewExportPath": telemetry}
        keys = {key.casefold() for key in managed}
        data = {key: value for key, value in data.items() if key.casefold() not in keys}
        data.update(managed)
        # Existing mission rotation, ban/staff lists and timing belong to the owner.
        defaults = {"ModdedServer": False, "BanListPaths": ["ban_list.txt"],
                    "DisableErrorKick": False, "ErrorKickImmuneListPaths": [], "StaffListPaths": [],
                    "IdleBypass": False, "NoPlayerStopTime": 30.0, "PostMissionDelay": 30.0,
                    "EnableTacviewRecording": False, "RotationType": "Sequence",
                    "MissionRotation": [{"Key": {"Group": "BuiltIn", "Name": choice}, "MaxTime": 7200.0}
                                        for choice in ("Escalation", "Terminal Control", "Cold Front")]}
        for key, value in defaults.items():
            data.setdefault(key, value)
        return (json.dumps(data, ensure_ascii=False, allow_nan=False, indent=2) + "\n").encode()
    _managed_file(base, [], "DedicatedServerConfig.json", update)
