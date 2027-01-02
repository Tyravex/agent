"""Keep the allocated UDP port and root-owned executable independent of owner startup files."""
import re
import stat

def launch_nzp(base, values, port):
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME']) or not re.fullmatch(r'[a-z0-9][a-z0-9_-]{0,47}',values['MAP_NAME']):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    # Validate the selected map without following a project or map symlink, including FIFOs.
    descriptors=[]
    try:
        fd=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW);descriptors.append(fd)
        for component in ['nzp','maps']:
            fd=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd);descriptors.append(fd)
        fd=os.open(values['MAP_NAME']+'.bsp',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=fd);descriptors.append(fd)
        info=os.fstat(fd)
        if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or not 1<=info.st_size<=32*1024**2:raise ValueError('NATIVE_NZP_MAP_INVALID')
    finally:
        for fd in reversed(descriptors):os.close(fd)
    # Never execute config.cfg/autoexec.cfg implicitly; managed settings are regenerated for every start.
    _managed_file(base,['nzp'],'nzp.rc',lambda _old:b'// Tyravex-managed dedicated startup.\nstuffcmds\n')
    settings=(f'hostname "{values["SERVER_NAME"]}"\nport {port}\nskill {values["SKILL"]}\n').encode()
    _managed_file(base,['nzp'],'.tyravex-managed.cfg',lambda _old:settings)
    os.environ.update(HOME='/tmp',SDL_VIDEODRIVER='dummy',SDL_AUDIODRIVER='dummy')
    binary='/opt/tyravex/nzp/nzportable'
    os.execv(binary,[binary,'-dedicated',values['MAX_PLAYERS'],'-basedir',str(base),'-game','nzp','-port',port,'+vid_renderer','headless','+exec','.tyravex-managed.cfg','+map',values['MAP_NAME']])
