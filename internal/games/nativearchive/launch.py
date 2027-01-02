"""Expand compiled arguments and replace this process; never evaluate shell or archive scripts."""
import json
import os
from pathlib import Path
import re
import sys
import secrets


def launch(recipe):
    base = Path("/app/project").resolve(strict=True)
    binary = (base / recipe["binary"]).resolve(strict=True)
    directory = (base / recipe["directory"]).resolve(strict=True)
    if not binary.is_relative_to(base) or not directory.is_relative_to(base) or not binary.is_file() or not directory.is_dir():
        raise ValueError("NATIVE_GAME_PATH_INVALID")
    port = os.environ.get("TYRAVEX_GAME_HOST_PORT", "")
    if not re.fullmatch(r"[0-9]+", port) or not 1024 <= int(port) <= 65535-max(p["hostOffset"] for p in recipe["ports"]):
        raise ValueError("NATIVE_GAME_PORT_INVALID")
    if recipe["id"] == "assaultcube":
        key=os.environ.get("SERVER_KEY", "")
        lan=os.environ.get("LAN_ONLY", "true")
        if lan not in ("true","false") or (key and not re.fullmatch(r"[0-9a-f]{64}", key)) or (lan=="false" and not key):
            raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
        # Private launch parameters keep the owner's authentication key out of Docker arguments and console output.
        _managed_file(base.parent,[".native-assaultcube"],"params.cfg",lambda _old: (("-Y"+key+"\n") if key else "").encode())
    replacements = {"game": port}
    if recipe["id"] == "assaultcube":
        replacements["master"] = "localhost" if lan=="true" else "ms.cubers.net"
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
    if recipe["id"] == "ddnet":
        # A persistent private config prevents default RCON credentials from appearing in server output.
        def quote(value):
            return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'
        automatic = {}
        def private_password(previous):
            if previous and not re.fullmatch(rb"[0-9a-f]{48}", previous):
                raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
            value = previous or secrets.token_hex(24).encode()
            automatic["value"] = value.decode()
            return value
        _managed_file(base.parent,[".native-ddnet"],"rcon.key",private_password)
        def config(_previous):
            password = replacements["RCON_PASSWORD"] or automatic["value"]
            return ("sv_map Tutorial\nexec autoexec_server.cfg\n" +
                "sv_port " + port + "\nsv_name " + quote(replacements["SERVER_NAME"]) +
                "\nsv_max_clients " + replacements["MAX_PLAYERS"] +
                "\nsv_register " + ("0" if replacements["LAN_ONLY"] == "true" else "1") +
                "\nsv_rcon_password " + quote(password) +
                "\nsv_test_cmds 0\nec_port 0\nlogfile \"\"\n").encode()
        _managed_file(base.parent,[".native-ddnet"],"managed.cfg",config)
        _managed_file(directory,["userdata"],".tyravex",lambda _old:b"")
        _managed_file(directory,[],"storage.cfg",lambda _old:("add_path " + str(directory/"userdata") + "\nadd_path $DATADIR\nadd_path $CURRENTDIR\n").encode())
    if recipe["id"] == "factorio":
        configure_factorio(base,directory,binary,replacements,port)
    if recipe["id"] == "kissmp":
        configure_kissmp(base,directory,replacements,port)
    if recipe["id"] == "cuberite":
        configure_cuberite(directory,replacements,port)
    if recipe["id"] == "beammp":
        configure_beammp(base, directory, replacements, port)
    if recipe["id"] == "soldat":
        configure_soldat(base, directory, replacements, port)
    if recipe["id"] == "cs2d":
        configure_cs2d(base, directory, replacements, port)
    if recipe["id"] == "gtac":
        configure_gtac(base, directory, replacements, port)
    if recipe["id"] == "mindustry":
        replacements["world"] = configure_mindustry(directory, replacements, port)
    if recipe["id"] == "limbo":
        configure_limbo(directory, replacements, port)
    if recipe["id"] == "impostor":
        configure_impostor(directory, os.environ.get("TYRAVEX_GAME_ADVERTISED_IP", ""), port)
    if recipe["id"] == "nanolimbo":
        configure_nanolimbo(directory, replacements, port)
    if recipe["id"] == "openmp":
        configure_openmp(directory, replacements, port)
    if recipe["id"] == "luanti":
        configure_luanti(directory, replacements, port)
    if recipe["id"] == "sauerbraten":
        configure_sauerbraten(base, directory, replacements, port)
    if recipe["id"] == "rimworld-together":
        configure_rimworld_together(base, directory, replacements, port)
    if recipe["id"] == "multi-theft-auto":
        configure_mta(directory, replacements, port)
    if recipe["id"] == "clone-hero":
        configure_clone_hero(base, directory, replacements, port)
    if recipe["id"] == "powernukkitx":
        configure_powernukkitx(base, directory, replacements, port)
    if recipe["id"] == "openra":
        configure_openra(base, replacements, port)
    if recipe["id"] == "openrct2":
        replacements["world"] = configure_openrct2(base, replacements, port)
    if recipe["id"] == "mcgalaxy":
        # Upstream replaces properties on save; newly written identity/config files must stay private.
        os.umask(0o077)
        configure_mcgalaxy(base, replacements, port)
    if recipe["id"] == "lac-online":
        configure_lac_online(base, replacements, port)
    # One regex pass prevents placeholder-like user text from being expanded a second time.
    arguments = [re.sub(r"\{([A-Z_]+|game|master|world)\}", lambda match: replacements[match[1]], argument) for argument in recipe["args"]]
    if recipe["id"] == "neverwinter-nights-ee":
        arguments = configure_nwn(base, replacements, port)
    os.chdir(directory)
    if recipe["id"] == "teeworlds":
        launch_teeworlds(base, replacements, port)
    if recipe["id"] == "supertuxkart":
        launch_supertuxkart(base, replacements, port)
    if recipe["id"] == "srb2":
        launch_srb2(base, replacements, port)
    if recipe["id"] == "nzp":
        launch_nzp(base, replacements, port)
    if recipe["id"] == "assetto-server":
        launch_assetto(base, replacements, port)
    if recipe["id"] == "dmp":
        raise SystemExit(supervise_dmp(base, replacements, port))
    if recipe["id"] == "clusterio":
        raise SystemExit(supervise_clusterio(base, replacements, port))
    if recipe["id"] == "beammp":
        raise SystemExit(supervise_beammp(binary, arguments))
    if recipe["id"] == "mindustry":
        raise SystemExit(supervise_mindustry(Path("/opt/java/openjdk/bin/java"), arguments, directory))
    if recipe["id"] in ("limbo", "nanolimbo", "powernukkitx"):
        raise SystemExit(supervise_application(Path("/opt/java/openjdk/bin/java"), arguments, stop_command=b"stop"))
    if recipe["id"] == "openmp":
        raise SystemExit(supervise_application(binary, arguments, stop_command=b"exit"))
    if recipe["id"] == "multi-theft-auto":
        raise SystemExit(supervise_mta(binary, arguments))
    if recipe["id"] == "openrct2":
        raise SystemExit(supervise_openrct2(binary, arguments, directory))
    if recipe["id"] == "neverwinter-nights-ee":
        raise SystemExit(supervise_nwn(binary, arguments, base, replacements))
    if recipe["id"] == "openra":
        dotnet = Path("/opt/tyravex/dotnet/dotnet")
        os.execv(dotnet, [str(dotnet), str(binary), *arguments])
    os.execv(binary, [str(binary), *arguments])


if __name__ == "__main__":
    try:
        launch(json.loads(sys.argv[1]))
    except Exception as error:
        # Only closed, non-secret recovery codes may reach the console.
        if str(error) in ("NATIVE_NWN_MODULE_REQUIRED", "NATIVE_NWN_CHECKPOINT_MISMATCH", "NATIVE_NWN_CHECKPOINT_SLOT_IN_USE", "NATIVE_NWN_CHECKPOINT_REQUIRES_RECOVERY"):
            print(str(error), file=sys.stderr)
        print("NATIVE_GAME_START_FAILED", file=sys.stderr)
        raise SystemExit(1)
