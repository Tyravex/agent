"""An Egg update must never turn a Vanilla installation into a legacy-engine installation."""
import hashlib,json,os,pathlib,stat

def configure_native_game(recipe,base):
    selected=recipe.get('selectedProfile') or 'vanilla'
    if selected not in {'vanilla','rehlds'}:raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
    path=pathlib.Path('/app/.tyravex-rehlds-install.json')
    if selected=='vanilla':
        if path.exists() or path.is_symlink():raise ValueError('STEAM_GAME_CONFIGURATION_INVALID')
        return
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    with os.fdopen(fd,'rb') as stream:
        info=os.fstat(stream.fileno());assert stat.S_ISREG(info.st_mode) and info.st_size<=8192
        receipt=json.loads(stream.read(8193))
    runtime=pathlib.Path('/opt/tyravex/rehlds')
    assert receipt['schema']==1 and receipt['profile']=='rehlds' and receipt['identitySha256']==hashlib.sha256((runtime/'identity.json').read_bytes()).hexdigest()
    files=json.loads((runtime/'files.json').read_bytes())
    # Keep compiled engine identity separate from owner maps/configuration; no executable catalog data.
    for name in ['hlds_linux','engine_i486.so','cstrike/dlls/cs.so','steam_appid.txt']:
        fd=os.open(base/name,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
        with os.fdopen(fd,'rb') as stream:
            info=os.fstat(stream.fileno());assert stat.S_ISREG(info.st_mode) and info.st_size==files[name]['bytes']
            assert hashlib.sha256(stream.read(files[name]['bytes']+1)).hexdigest()==files[name]['sha256']
