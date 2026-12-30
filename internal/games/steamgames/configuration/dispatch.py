"""Dispatch only compiled configuration handlers; catalog input never selects executable code."""
def configure_native_game(recipe, base):
    mode = recipe.get('configuration')
    if mode is None:
        return
    handlers = {'barotrauma': configure_barotrauma, 'craftopia': configure_craftopia, 'arma-reforger': configure_reforger, 'citadel': configure_citadel, 'dont-starve-together': configure_dst}
    handler = handlers.get(mode)
    if handler is None:
        raise SystemExit('STEAM_GAME_CONFIGURATION_UNSUPPORTED')
    handler(recipe, base)
