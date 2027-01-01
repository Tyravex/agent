"""Project settings are input only; a private native snapshot owns ports and executable policy."""
import math
import os
import re
import stat
from pathlib import Path

def dmp_world(base):
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        child=os.open('Universe',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=directory);os.close(directory);directory=child
        descriptor=os.open('subspace.txt',os.O_RDONLY|os.O_NONBLOCK|os.O_NOFOLLOW,dir_fd=directory)
        with os.fdopen(descriptor,'rb') as stream:
            metadata=os.fstat(stream.fileno())
            if not stat.S_ISREG(metadata.st_mode) or metadata.st_nlink!=1 or metadata.st_size>4096:raise ValueError('NATIVE_DMP_WORLD_REQUIRES_RECOVERY')
            raw=stream.read(4097)
        lines=[line.strip() for line in raw.decode('utf-8-sig').splitlines() if line.strip() and not line.lstrip().startswith('#')]
        if len(lines)!=4 or not re.fullmatch(r'[0-9]{1,10}',lines[0]) or int(lines[0])>2147483647 or not re.fullmatch(r'[0-9]{1,19}',lines[1]) or not 1<=int(lines[1])<=3155378975999999999:raise ValueError('NATIVE_DMP_WORLD_REQUIRES_RECOVERY')
        planet,speed=float(lines[2]),float(lines[3])
        if not math.isfinite(planet) or not math.isfinite(speed) or not 0<=planet<=1e15 or not 0<=speed<=1e6:raise ValueError('NATIVE_DMP_WORLD_REQUIRES_RECOVERY')
        return {'id':int(lines[0]),'planetTime':planet,'speed':speed}
    except (OSError,ValueError,UnicodeError):
        raise ValueError('NATIVE_DMP_WORLD_REQUIRES_RECOVERY') from None
    finally:os.close(directory)

def configure_dmp(base,values,port):
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME']):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    dmp_world(base)
    captured={}
    def transform(raw):
        if len(raw)>131072:raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        lines=raw.decode('utf-8-sig').splitlines();data={}
        for line in lines:
            stripped=line.strip()
            if not stripped or stripped.startswith('#'):continue
            if '=' not in line:raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            key,value=line.split('=',1);key=key.strip();value=value.strip()
            if not re.fullmatch(r'[A-Za-z][A-Za-z0-9]{0,63}',key) or key in data or any(ord(c)<32 or ord(c)==127 for c in value):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            data[key]=value
        # Native restart reads only this private snapshot, never a concurrently edited public port.
        data.update(address='0.0.0.0',port=port,supportIpv6='False',httpPort='0',modpackMode='NONE',screenshotDirectory='',serverName=values['SERVER_NAME'],maxPlayers=values['MAX_PLAYERS'],gameMode=values['GAME_MODE'],warpMode=values['WARP_MODE'],gameDifficulty=values['DIFFICULTY'],whitelisted='True' if values['WHITELIST_ENABLED']=='true' else 'False')
        payload=('# Managed fields are reapplied by Tyravex at startup.\n'+''.join(key+'='+value+'\n' for key,value in data.items())).encode()
        captured['settings']=payload;return payload
    _managed_file(base,['Config'],'Settings.txt',transform)
    # Directory descriptors reject project/private symlink components before any native process starts.
    _managed_file(base,['logs'],'.tyravex-managed',lambda _:b'')
    _managed_file(base.parent,['.native-dmp'],'Settings.txt',lambda _:captured['settings'])
    # Gameplay, moderation lists and mod-control remain ordinary project data.
    # Only the derived Settings snapshot is private and can be regenerated from public input.


def supervise_dmp(base,values,port):
    # Native saves replace files; protect their new inodes as well as our initial snapshot.
    os.umask(0o077)
    configure_dmp(base,values,port)
    return supervise_application(Path("/opt/tyravex/dotnet/dotnet"),["/opt/tyravex/dmp/DMPServer.dll"],stop_command=b"/shutdown",signal_command=b"/shutdown")
