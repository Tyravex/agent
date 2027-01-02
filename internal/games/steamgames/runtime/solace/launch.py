"""Keep original engine inputs immutable and expose only bounded configuration, worlds and logs."""
import json
import os
from pathlib import Path
import stat
from bounded_file import _managed_file
from configuration import transform
from supervisor import supervise


def checked_world(root):
    if not stat.S_ISDIR(root.lstat().st_mode):raise ValueError('SOLACE_DATA_PATH_INVALID')
    count=0;total=0
    for parent,directories,files in os.walk(root,followlinks=False):
        for name in directories+files:
            info=(Path(parent)/name).lstat();count+=1
            if not (stat.S_ISDIR(info.st_mode) or stat.S_ISREG(info.st_mode)):raise ValueError('SOLACE_DATA_PATH_INVALID')
            if stat.S_ISREG(info.st_mode):
                if info.st_nlink!=1:raise ValueError('SOLACE_DATA_PATH_INVALID')
                total+=info.st_size
            if count>20000 or total>768*1024**2:raise ValueError('SOLACE_DATA_LIMIT_REACHED')


def fixed_link(path,target):
    if path.is_symlink():
        if os.readlink(path)!=str(target):raise ValueError('SOLACE_PRIVATE_PATH_INVALID')
    elif path.exists():raise ValueError('SOLACE_PRIVATE_PATH_INVALID')
    else:os.symlink(target,path)


def main():
    root=Path('/app');project=root/'project';private=root/'.native-solace';runtime=Path('/opt/tyravex/solace')
    os.umask(0o077)
    _managed_file(root,[private.name,'home','.config','unity3d','Big Kitty Games','Solace Crafting'],'.tyravex',lambda _old:b'')
    _managed_file(root,[private.name,'logs'],'.tyravex',lambda _old:b'')
    _managed_file(root,[private.name,'home','.steam','sdk64'],'.tyravex',lambda _old:b'')
    _managed_file(project,['Worlds'],'.tyravex',lambda _old:b'')
    checked_world(project/'Worlds')
    values={key:os.environ[key] for key in ['SERVER_NAME','DESCRIPTION','MAX_PLAYERS','WORLD_NAME'] if key in os.environ}
    port=os.environ['TYRAVEX_GAME_HOST_PORT'];captured=[]
    def update(old):
        data=transform(old,values,port);captured.append(data);return data
    _managed_file(project,[],'servercfg.dat',update)
    folders=[private.name,'home','.config','unity3d','Big Kitty Games','Solace Crafting']
    _managed_file(root,folders,'servercfg.dat',lambda _old:captured[0])
    settings=private/'home/.config/unity3d/Big Kitty Games/Solace Crafting'
    fixed_link(settings/'Worlds',project/'Worlds')
    fixed_link(private/'home/.steam/sdk64/steamclient.so',Path('/opt/steamcmd/linux64/steamclient.so'))
    config=json.loads(captured[0]);os.chdir(runtime/'base')
    os.environ.update(HOME=str(private/'home'),XDG_CONFIG_HOME=str(private/'home/.config'),
                      LD_LIBRARY_PATH=str(runtime/'base')+':'+str(runtime/'base/Solace Crafting_Data/Plugins')+':/opt/steamcmd/linux64')
    # No owner executable, assembly, startup script or GUI command is accepted.
    raise SystemExit(supervise(runtime/'base/Solace Crafting.x86_64',int(port),config['worldSaveToUse']))


if __name__=='__main__':
    try:main()
    except Exception:raise SystemExit('SOLACE_RUNTIME_CONFIGURATION_INVALID') from None
