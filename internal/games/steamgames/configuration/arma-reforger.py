"""Manage Reforger transport and public settings without embedding provider configuration files."""
import json

def configure_reforger(recipe, base):
    target=base/'config.json'
    data={}
    try:
        descriptor=os.open(target,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    except FileNotFoundError:
        descriptor=None
    if descriptor is not None:
        with os.fdopen(descriptor,'rb') as stream:
            metadata=os.fstat(stream.fileno())
            if not stat.S_ISREG(metadata.st_mode) or metadata.st_size>131072:
                raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
            raw=stream.read(131073)
        if len(raw)>131072:
            raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        def unique_object(pairs):
            result={}
            for key,value in pairs:
                if key in result:raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
                result[key]=value
            return result
        data=json.loads(raw.decode('utf-8'),object_pairs_hook=unique_object)
    if not isinstance(data,dict):raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    game=data.setdefault('game',{})
    if not isinstance(game,dict):raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    values={field['name']:os.environ.get(field['name'],field['default']) for field in recipe['variables']}
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024<=primary<=65534:raise SystemExit('STEAM_GAME_PORT_INVALID')
    data.update(bindAddress='0.0.0.0',bindPort=primary,publicPort=primary)
    data.pop('publicAddress',None)
    for key in ['gameHostBindAddress','gameHostBindPort','gameHostRegisterBindAddress','gameHostRegisterBindPort','steamQueryPort']:
        data.pop(key,None)
    data['a2s']={'address':'0.0.0.0','port':primary+1}
    # Remote console has no allocated port or credentials in this recipe.
    data.pop('rcon',None)
    game.update(name=values['SERVER_NAME'],maxPlayers=int(values['MAX_PLAYERS']),password=values['SERVER_PASSWORD'])
    game.setdefault('passwordAdmin','')
    game.setdefault('admins',[])
    game.setdefault('scenarioId','{ECC61978EDCC2B5A}Missions/23_Campaign.conf')
    game.setdefault('visible',False)
    game.setdefault('crossPlatform',False)
    game.setdefault('mods',[])
    game.setdefault('gameProperties',{'serverMaxViewDistance':1600,'serverMinGrassDistance':50,'networkViewDistance':1000,'disableThirdPerson':False,'battlEye':True})
    temporary=None
    try:
        with tempfile.NamedTemporaryFile(mode='w',encoding='utf-8',dir=base,prefix='.reforger-',delete=False) as output:
            temporary=output.name
            os.fchmod(output.fileno(),0o600)
            json.dump(data,output,ensure_ascii=False,allow_nan=False,indent=2)
            output.write('\n');output.flush();os.fsync(output.fileno())
        os.replace(temporary,target)
        temporary=None
    finally:
        if temporary is not None:os.unlink(temporary)
