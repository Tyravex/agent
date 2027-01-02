"""Install only fixed runtime metadata; identified reinstalls preserve owner worlds and preferences."""
from pathlib import Path
import hashlib
import json
import os
import stat
import tempfile
from bounded_file import _managed_file

MARKER='.tyravex-solace.json'
PLACEHOLDER=b'# The agent selects the immutable reviewed Solace Crafting server.\n'


def read_regular(path,maximum):
    descriptor=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
    with os.fdopen(descriptor,'rb') as stream:
        info=os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>maximum:
            raise ValueError('SOLACE_INSTALLATION_INVALID')
        data=stream.read(maximum+1)
    if len(data)>maximum:raise ValueError('SOLACE_INSTALLATION_INVALID')
    return data


def install(root=Path('/app'),runtime=Path('/opt/tyravex/solace')):
    identity_raw=read_regular(runtime/'identity.json',32768)
    identity=json.loads(identity_raw)
    if (identity.get('appId')!=1086950 or identity.get('buildId')!='27525334'
            or identity.get('allAudioExcluded') is not True or identity.get('fileCount')!=1124):
        raise ValueError('SOLACE_INSTALLATION_INVALID')
    binary=read_regular(runtime/'base/Solace Crafting.x86_64',16384)
    if hashlib.sha1(binary).hexdigest()!='38444fda1321c964152b059eb3ca3696919fdee5':
        raise ValueError('SOLACE_INSTALLATION_INVALID')
    disk=os.environ.get('TYRAVEX_DISK_MB','')
    if not disk.isdecimal() or not 2048<=int(disk)<=16*1024*1024:raise ValueError('SOLACE_DISK_LIMIT')
    if not stat.S_ISDIR(root.lstat().st_mode):raise ValueError('SOLACE_INSTALLATION_INVALID')
    project=root/'project';os.umask(0o077)
    marker={'schema':1,'appId':1086950,'buildId':'27525334','identitySha256':hashlib.sha256(identity_raw).hexdigest()}
    raw=(json.dumps(marker,sort_keys=True)+'\n').encode()
    if project.is_symlink():raise ValueError('SOLACE_EXISTING_PROJECT')
    if project.exists() and (not project.is_dir() or any(project.iterdir())):
        if json.loads(read_regular(project/MARKER,1024))!=marker:raise ValueError('SOLACE_EXISTING_PROJECT')
        # Refresh the non-executable marker only; no owner file is evaluated by the launcher.
        _managed_file(root,['project','bin'],'solace-server',lambda _old:PLACEHOLDER)
        _managed_file(root,['project'],MARKER,lambda _old:raw)
    else:
        with tempfile.TemporaryDirectory(prefix='.solace-install-',dir=root) as temporary:
            target=Path(temporary)/'project';target.mkdir(mode=0o700)
            (target/'bin').mkdir(mode=0o700)
            (target/'bin/solace-server').write_bytes(PLACEHOLDER)
            (target/MARKER).write_bytes(raw)
            (target/'README-TYRAVEX.txt').write_text(
                'Solace Crafting 1.2.4.0, public Linux build 27525334. '
                'The reviewed direct-IP profile is unlisted, requires Steam IDs and disables '
                'remote admin/moderator passwords. The panel restores the allocated TCP port. '
                'Only SERVER_NAME, DESCRIPTION, MAX_PLAYERS and WORLD_NAME are editable preferences. '
                'Worlds persist in Worlds; private configuration and logs live in the service volume. '
                'The original server has no supported stdin console. SIGINT stops the native process. '
                'The headless optional GTK plugin warning is retained. No client or audio streams '
                'are installed. Recognized reinstall preserves owner files. Stop and back up the '
                'whole volume before changing software. External joining and multiplayer capacity '
                'require separate validation.\n',encoding='utf-8')
            if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):
                raise ValueError('SOLACE_EXISTING_PROJECT')
            os.rename(target,project)
    print('SOLACE_INSTALLATION_VERIFIED',flush=True)


if __name__=='__main__':
    try:install()
    except Exception:raise SystemExit('SOLACE_INSTALLATION_INVALID') from None
