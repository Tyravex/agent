"""Launch immutable server inputs with managed configuration and isolated persistent saves."""
import os
from pathlib import Path
import stat
from bounded_file import _managed_file
from configuration import transform
from supervisor import supervise


def checked_world(root):
    count=0;size=0
    if not stat.S_ISDIR(root.lstat().st_mode):raise ValueError('TACHYON_DATA_LINK_REJECTED')
    for parent,directories,files in os.walk(root,followlinks=False):
        for name in directories+files:
            path=Path(parent)/name;info=path.lstat();count+=1
            if not (stat.S_ISDIR(info.st_mode) or stat.S_ISREG(info.st_mode)):
                raise ValueError('TACHYON_DATA_LINK_REJECTED')
            if stat.S_ISREG(info.st_mode):
                if info.st_nlink!=1:raise ValueError('TACHYON_DATA_LINK_REJECTED')
                size+=info.st_size
            if count>20000 or size>768*1024**2:raise ValueError('TACHYON_DATA_LIMIT_REACHED')


def fixed_link(path,target):
    # Targets are selected by compiled runtime code, never by configuration fields.
    if path.is_symlink():
        if os.readlink(path)!=str(target):raise ValueError('TACHYON_PRIVATE_PATH_INVALID')
    elif path.exists():raise ValueError('TACHYON_PRIVATE_PATH_INVALID')
    else:os.symlink(target,path)


def main():
    project=Path('/app/project');private=project.parent/'.native-tachyon'
    runtime=Path('/opt/tyravex/tachyon');assets=runtime/'assets'
    os.umask(0o077)
    _managed_file(project.parent,[private.name,'state'],'.tyravex',lambda _old:b'')
    _managed_file(project,['DataBase'],'.tyravex',lambda _old:b'')
    checked_world(project/'DataBase')
    values={key:os.environ.get(key,default) for key,default in {'AUTOSAVE_SECONDS':'300','LEVEL_TIMEOUT_SECONDS':'120'}.items()}
    port=os.environ['TYRAVEX_GAME_HOST_PORT'];captured=[]
    def owner(old):
        raw=transform((assets/'config.cfg').read_bytes(),old,values,port);captured.append(raw);return raw
    _managed_file(project,[],'config.cfg',owner)
    _managed_file(private,['state'],'config.cfg',lambda _old:captured[0])
    for name in ['models','WorldGen','hazards.cfg','npc_races.cfg','player_races.cfg','subversion.dat']:
        fixed_link(private/'state'/name,assets/name)
    fixed_link(private/'state/DataBase',project/'DataBase')
    os.environ.update(HOME=str(private),JAVA_HOME='/opt/java/openjdk')
    os.chdir(private/'state')
    # The original JAR resolves manifest Class-Path '.' beside immutable server.jar.
    # No owner JAR, class, world-generation script or startup executable is loaded.
    raise SystemExit(supervise('/opt/java/openjdk/bin/java',
        ['-Djava.awt.headless=true','-Djava.net.preferIPv4Stack=true','-XX:ActiveProcessorCount=1',
         '-Xms64m','-XX:MaxRAMPercentage=50','-jar',str(runtime/'server.jar')],int(port)))


if __name__=='__main__':main()
