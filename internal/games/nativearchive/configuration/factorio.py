"""Prepare private Factorio settings and create a first save without replacing an owner's world."""
import json
import os
import secrets
import stat
import subprocess
import tempfile


def configure_factorio(base, directory, binary, values, port):
    public = values["LAN_ONLY"] == "false"
    if public and not (values["FACTORIO_USERNAME"] and values["FACTORIO_TOKEN"]):
        raise ValueError("NATIVE_GAME_CONFIGURATION_INVALID")
    userdata = directory / "userdata"
    # Descriptor-relative transforms reject links, FIFOs and oversized files before writes.
    _managed_file(directory, ["userdata", "saves"], ".tyravex", lambda _old: b"")
    _managed_file(directory, ["userdata", "mods"], "mod-list.json", lambda old: old or json.dumps({"mods": [
        {"name": "base", "enabled": True}, {"name": "quality", "enabled": False},
        {"name": "elevated-rails", "enabled": False}, {"name": "space-age", "enabled": False}
    ]}).encode())
    settings = {
        "name": values["SERVER_NAME"], "description": "", "tags": [],
        "max_players": int(values["MAX_PLAYERS"]),
        "visibility": {"public": public, "lan": True},
        "username": values["FACTORIO_USERNAME"] if public else "", "password": "",
        "token": values["FACTORIO_TOKEN"] if public else "", "game_password": values["SERVER_PASSWORD"],
        "require_user_verification": True, "allow_commands": "admins-only",
        "autosave_interval": 10, "autosave_slots": 3, "auto_pause": True,
        "autosave_only_on_server": True, "non_blocking_saving": False,
        "only_admins_can_pause_the_game": True,
    }
    _managed_file(base.parent, [".native-factorio"], "server-settings.json", lambda _old: json.dumps(settings).encode())
    config = ("[path]\nread-data="+str(directory/"data")+"\nwrite-data="+str(userdata)+"\n")
    _managed_file(base.parent, [".native-factorio"], "config.ini", lambda _old: config.encode())
    descriptor = os.open(userdata/"saves", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        def existing_save():
            found = False
            for name in os.listdir(descriptor):
                if not name.endswith(".zip") or name.startswith(".tyravex-new-"):
                    continue
                info = os.stat(name, dir_fd=descriptor, follow_symlinks=False)
                if not stat.S_ISREG(info.st_mode) or info.st_size == 0:
                    raise ValueError("NATIVE_FACTORIO_SAVE_INVALID")
                found = True
            return found
        if existing_save():
            return
        temporary = ".tyravex-new-"+secrets.token_hex(12)+".zip"
        try:
            # The fixed vendor binary creates a map; no archive-provided shell script is executed.
            with tempfile.TemporaryFile() as output:
                subprocess.run([str(binary), "--config", str(base.parent/".native-factorio/config.ini"),
                    "--mod-directory", str(userdata/"mods"), "--create", "/proc/self/fd/"+str(descriptor)+"/"+temporary],
                    cwd=directory, pass_fds=(descriptor,), stdout=output, stderr=subprocess.STDOUT,
                    check=True, timeout=120)
            metadata = os.stat(temporary, dir_fd=descriptor, follow_symlinks=False)
            if not stat.S_ISREG(metadata.st_mode) or metadata.st_size == 0:
                raise ValueError("NATIVE_FACTORIO_SAVE_INVALID")
            if not existing_save():
                # link is atomic and refuses an existing destination, unlike rename/replace.
                os.link(temporary, "Tyravex.zip", src_dir_fd=descriptor, dst_dir_fd=descriptor, follow_symlinks=False)
                os.fsync(descriptor)
        finally:
            try: os.unlink(temporary, dir_fd=descriptor)
            except FileNotFoundError: pass
    finally:
        os.close(descriptor)
