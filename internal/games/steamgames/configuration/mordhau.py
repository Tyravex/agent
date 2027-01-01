"""Manage private Mordhau scalars without erasing owner rotations or moderation."""
import re
import secrets


def configure_mordhau(recipe, base):
    name = os.environ.get("SERVER_NAME", "Tyravex Mordhau")
    port = os.environ.get("TYRAVEX_GAME_HOST_PORT", "")
    slots, tick = os.environ.get("MAX_PLAYERS", "8"), os.environ.get("MAX_TICK_RATE", "30")
    join, administrator = os.environ.get("JOIN_PASSWORD", ""), os.environ.get("ADMIN_PASSWORD", "")
    game_map = os.environ.get("STARTUP_MAP", "FFA_ThePit")
    secret_pattern = r"[A-Za-z0-9._~+/-]{12,64}"
    if (re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}", name) is None
            or re.fullmatch(r"[0-9]+", port) is None or not 1024 <= int(port) <= 65533
            or re.fullmatch(r"[0-9]+", slots) is None or not 1 <= int(slots) <= 16
            or re.fullmatch(r"[0-9]+", tick) is None or not 20 <= int(tick) <= 60
            or (join and re.fullmatch(secret_pattern, join) is None)
            or (administrator and re.fullmatch(secret_pattern, administrator) is None)
            or game_map not in ("FFA_ThePit", "TDM_Camp", "SKM_Grad")):
        raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
    os.umask(0o077)
    components = ["Mordhau", "Saved", "Config", "LinuxServer"]
    session = "/Script/Mordhau.MordhauGameSession"
    mode = "/Script/Mordhau.MordhauGameMode"
    def game(values):
        inherited = [value for key, value in values.get(session.casefold(), []) if key.casefold() == "adminpassword"]
        if len(inherited) > 1:
            raise ValueError("STEAM_GAME_CONFIGURATION_INVALID")
        # A blank panel field never installs a shared/default administrator password.
        chosen = administrator or (inherited[0] if inherited and re.fullmatch(secret_pattern, inherited[0]) else secrets.token_urlsafe(32))
        result = {session: {"ServerName": name, "MaxSlots": slots, "ServerPassword": join, "AdminPassword": chosen}}
        if not any(key.lstrip("+-.!").casefold() == "maprotation" for key, _value in values.get(mode.casefold(), [])):
            result[mode] = {"MapRotation": game_map}
        return result
    _managed_unreal_ini(base, components, "Game.ini", game)
    _managed_unreal_ini(base, components, "Engine.ini", lambda _values: {
        "/Script/OnlineSubsystemUtils.IpNetDriver": {"NetServerMaxTickRate": tick}
    })
