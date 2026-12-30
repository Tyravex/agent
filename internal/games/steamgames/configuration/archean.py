"""Apply reviewed Archean bindings without discarding unrelated owner rules or worlds."""

def configure_archean(recipe,base):
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024<=primary<=65535:raise ValueError('invalid allocation')
    def settings(parser):
        server=_managed_section(parser,'server')
        server['server_public_name']=os.environ.get('SERVER_NAME','Tyravex')
        server['max_simultaneous_players']=os.environ.get('MAX_PLAYERS','4')
        server['password']=os.environ.get('SERVER_PASSWORD','')
        server['accept_remote_connections']='yes'
        # Listing is opt-in. Preserve an owner's explicit visibility and selected world.
        if 'server_online' not in server:server['server_online']='no'
        game=_managed_section(parser,'game')
        if 'world' not in game or not game['world'].strip():game['world']='Tyravex'
        if 'spawn' not in game:game['spawn']='earth'
        _managed_section(parser,'networking')['listen_port']=str(primary)
    _managed_ini(base,['Archean-data','server'],'server.ini',settings)
