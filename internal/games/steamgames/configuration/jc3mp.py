"""Keep owner JSON while enforcing identity ports and private native configuration."""
import json
import re


def configure_jc3mp(recipe, base):
    name = os.environ.get("SERVER_NAME", "Tyravex JC3MP")
    port, slots = os.environ.get("TYRAVEX_GAME_HOST_PORT", ""), os.environ.get("MAX_PLAYERS", "8")
    secret = os.environ.get("JOIN_PASSWORD", "")
    public, tick = os.environ.get("ADVERTISE_ONLINE", "false"), os.environ.get("MAX_TICK_RATE", "30")
    if (not name.strip() or len(name.encode()) > 64
            or any(ord(c) < 32 or ord(c) in (127, 133, 0x2028, 0x2029) for c in name)
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65532
            or re.fullmatch(r"[0-9]+", slots) is None or not 1 <= int(slots) <= 32
            or re.fullmatch(r"[0-9]+", tick) is None or not 10 <= int(tick) <= 60
            or (secret and re.fullmatch(r"[A-Za-z0-9._~+/-]{12,64}", secret) is None)
            or public not in ("true", "false")):
        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")

    def pairs(items):
        result, seen = {}, set()
        for key, value in items:
            if key.casefold() in seen:
                raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
            seen.add(key.casefold())
            result[key] = value
        return result

    def update(previous):
        data = json.loads(previous.decode("utf-8-sig"), object_pairs_hook=pairs,
                          parse_constant=lambda _value: (_ for _ in ()).throw(ValueError("invalid number"))) if previous else {}
        if not isinstance(data, dict):
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        managed = {"name": name, "maxPlayers": int(slots), "password": secret,
                   "host": "0.0.0.0", "port": int(port), "queryPort": int(port) + 1,
                   "steamPort": int(port) + 2, "httpPort": int(port) + 3,
                   "maxTickRate": int(tick), "announce": public == "true",
                   # The panel banner is not uploaded to a vendor endpoint or read from an arbitrary path.
                   "logo": "", "bannerUploadUrl": "https://platform-services.just-cause.mp/server-banners/upload"}
        keys = {key.casefold() for key in managed}
        data = {key: value for key, value in data.items() if key.casefold() not in keys}
        data.update(managed)
        data.setdefault("description", "Tyravex JC3MP dedicated server")
        data.setdefault("requiredDLC", [])
        data.setdefault("logLevel", 2)
        return (json.dumps(data, ensure_ascii=False, allow_nan=False, indent=2) + "\n").encode()

    # Native replacements inherit private permissions; the joining password never belongs in argv.
    os.umask(0o077)
    _managed_file(base, [], "config.json", update)
