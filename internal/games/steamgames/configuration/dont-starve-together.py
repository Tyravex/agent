"""Manage a single supported master shard; online mode requires the owner's Klei token."""
def configure_dst(recipe,base):
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 10998<=primary<=11018:raise ValueError('invalid allocation')
    offline=os.environ.get('LAN_ONLY','true')=='true'
    token=os.environ.get('CLUSTER_TOKEN','')
    if token and (not token.isascii() or any(ord(char)<33 or ord(char)>126 for char in token)):raise ValueError('invalid token')
    if not offline and not token:raise ValueError('online token required')
    components=['storage','DoNotStarveTogether','Tyravex']
    def cluster(parser):
        network=_managed_section(parser,'NETWORK')
        network['cluster_name']=os.environ.get('SERVER_NAME','Tyravex')
        network['offline_cluster']='true' if offline else 'false'
        network['lan_only']='true' if offline else 'false'
        game=_managed_section(parser,'GAMEPLAY');game['max_players']=os.environ.get('MAX_PLAYERS','6')
        if 'game_mode' not in game:game['game_mode']='survival'
        # A multi-shard cluster needs a separate reviewed lifecycle; do not silently spawn a second server.
        _managed_section(parser,'SHARD')['shard_enabled']='false'
    def server(parser):
        _managed_section(parser,'NETWORK')['server_port']=str(primary)
        steam=_managed_section(parser,'STEAM');steam['authentication_port']=str(primary+1);steam['master_server_port']=str(primary+2)
        _managed_section(parser,'SHARD')['is_master']='true'
    _managed_file(base,components,'cluster_token.txt',lambda raw:token.encode('ascii'))
    _managed_ini(base,components,'cluster.ini',cluster)
    _managed_ini(base,components+['Master'],'server.ini',server)
