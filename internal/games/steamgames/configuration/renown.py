"""Preserve Renown owner saves while applying only compiled private server scalars."""
import json
import re
import secrets


def configure_renown(recipe, base):
    name = os.environ.get("SERVER_NAME", "Tyravex Renown")
    port = os.environ.get("TYRAVEX_GAME_HOST_PORT", "")
    slots, tick = os.environ.get("MAX_PLAYERS", "8"), os.environ.get("MAX_TICK_RATE", "30")
    join, administrator = os.environ.get("JOIN_PASSWORD", ""), os.environ.get("ADMIN_PASSWORD", "")
    save_name = os.environ.get("SAVE_NAME", "")
    secret_pattern = r"[A-Za-z0-9._~+/-]{12,64}"
    reserved = {"savegamemetadata", "playerfactionsaves", "adminwhitelist", "playertokens"}
    def valid_save(value):
        return re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_-]{0,31}", value) is not None and value.casefold() not in reserved
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", name) is None
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65534
            or re.fullmatch(r"[0-9]+", slots) is None or not 1 <= int(slots) <= 16
            or re.fullmatch(r"[0-9]+", tick) is None or not 20 <= int(tick) <= 60
            or (join and re.fullmatch(secret_pattern, join) is None)
            or (administrator and re.fullmatch(secret_pattern, administrator) is None)
            or (save_name and not valid_save(save_name))):
        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
    os.umask(0o077)
    auth = load_renown_vendor(base)
    components = ["Renown_Combat", "Saved", "Config", "LinuxServer"]
    section = "/Game/Core/Blueprints/Renown_GameInstance.Renown_GameInstance_C"
    def game(values):
        existing = {}
        for key, value in values.get(section.casefold(), []):
            normalized = key.casefold()
            if normalized in ("adminpassword", "gamesavename", "privatesession"):
                if normalized in existing:
                    raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
                existing[normalized] = value
        previous = existing.get("adminpassword", "")
        chosen = administrator or (previous if re.fullmatch(secret_pattern, previous) else secrets.token_urlsafe(32))
        world = save_name or existing.get("gamesavename", "Tyravex")
        # Native system saves share this directory: reject names that would overwrite them.
        if not valid_save(world):
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        managed = {"ServerName": name, "MaxPlayers": slots, "ServerPassword": join,
                   "AdminPassword": chosen, "GameSaveName": world, "EnableRCON": "False"}
        private_session = existing.get("privatesession", "True")
        if private_session.casefold() not in ("true", "false"):
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        managed["PrivateSession"] = private_session
        return {section: managed}
    _managed_unreal_ini(base, components, "Game.ini", game)
    _managed_unreal_ini(base, components, "Engine.ini", lambda _values: {"EpicOnlineServices": auth,
        "/Script/OnlineSubsystemRedpointEOS.EOSNetDriver": {"NetServerMaxTickRate": tick},
        "SystemSettings": {"t.MaxFPS": tick}})
    # Renown uses the Redpoint EOS driver; setting only IpNetDriver would target the wrong config.
    _managed_unreal_ini(base, components, "OnlineSubsystemRedpointEOS.ini", lambda _values: {
        "/Script/OnlineSubsystemRedpointEOS.EOSNetDriver": {"NetServerMaxTickRate": tick}
    })
