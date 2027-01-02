"""Start only the reviewed headless runtime with allocation-owned network settings."""
from pathlib import Path
import os
from bounded_file import _managed_file
from configuration import (transform_engine_config, transform_private_user_config,
                                 transform_server_config)
from supervisor import supervise


def main():
    base = Path("/app/project")
    private = base.parent / ".native-supertuxkart"
    port = os.environ["TYRAVEX_GAME_HOST_PORT"]
    values = {name: os.environ.get(name, default) for name, default in {
        "SERVER_NAME": "Tyravex Test", "MAX_PLAYERS": "8", "GAME_MODE": "3",
        "DIFFICULTY": "1", "JOIN_PASSWORD": ""}.items()}
    os.umask(0o077)
    # A separate, non-owner asset root overrides only the network configuration.
    # STK 1.5 clears the --root list while constructing FileManager; use its
    # supported asset-root environment variable rather than relying on that flag.
    _managed_file(base.parent, [private.name], ".tyravex", lambda _old: b"")
    trusted = Path("/opt/tyravex/supertuxkart/data/stk_config.xml").read_bytes()
    _managed_file(private, ["data"], "stk_config.xml", lambda _old: transform_engine_config(trusted, port))
    _managed_file(base, [], "server_config.xml", lambda old: transform_server_config(old, values, port))
    _managed_file(private, ["state", "config-0.10"], "config.xml", transform_private_user_config)
    # Reserve STK's atomic-save destination before it opens a persistent file.
    _managed_file(private, ["state", "config-0.10"], "config.xmlnew", lambda _old: b"")
    for parts in (("home",), ("xdg-data", "supertuxkart", "addons", "icons"),
                  ("xdg-data", "supertuxkart", "addons", "tmp"),
                  ("xdg-data", "supertuxkart", "screenshots"),
                  ("xdg-data", "supertuxkart", "replay"),
                  ("xdg-data", "supertuxkart", "grandprix"),
                  ("xdg-cache", "supertuxkart")):
        _managed_file(private, list(parts), ".tyravex", lambda _old: b"")
    os.environ.update({
        "HOME": str(private / "home"), "SUPERTUXKART_DATADIR": "/opt/tyravex/supertuxkart",
        "SUPERTUXKART_ASSETS_DIR": str(private / "data"), "SUPERTUXKART_SAVEDIR": str(private / "state"),
        "XDG_DATA_HOME": str(private / "xdg-data"), "XDG_CACHE_HOME": str(private / "xdg-cache")})
    binary = "/opt/tyravex/supertuxkart/supertuxkart"
    args = [binary, "--server-config=" + str(base / "server_config.xml"),
            "--stk-config=stk_config.xml", "--network-console", "--public-server",
            "--port=" + port, "--no-sound", "--log=nocolor"]
    os.chdir(base)
    raise SystemExit(supervise(binary, args[1:], int(port)))


if __name__ == "__main__":
    main()
