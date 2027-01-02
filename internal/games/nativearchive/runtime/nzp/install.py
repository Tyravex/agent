"""Seed the reviewed headless NZ:P data set into a fresh, empty service project."""
import hashlib,json,os,shutil,stat,sys,tempfile
from pathlib import Path

ENGINE='e983e288e692a829f38b39d40b22e030a64840a0'
CJSON='6d9f2443ab071f86e5d9b43025a40929ec41c46c'
QC_SHA='2213c6fcee888371087d5fae430d27c0f1943036024117659fc5b4d9492fbc52'
def install(recipe,root=Path('/app'),runtime=Path('/opt/tyravex/nzp')):
    if recipe['id']!='nzp' or recipe['eggKey']!='tyravex.nzp.server' or recipe['artifact']['sha256']!=QC_SHA or recipe['binary']!='bin/nzp':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    identity=runtime/'.tyravex-identity.json';info=identity.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>8192:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    data=json.loads(identity.read_bytes())
    if data['engineCommit']!=ENGINE or data['cjsonCommit']!=CJSON:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    project=root/'project'
    def empty():
        if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    empty();os.umask(0o077)
    source=runtime/'server'
    if not stat.S_ISDIR(source.lstat().st_mode):raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    entries=list(source.rglob('*'));size=0
    for path in entries:
        metadata=path.lstat()
        if not (stat.S_ISDIR(metadata.st_mode) or stat.S_ISREG(metadata.st_mode)) or stat.S_ISREG(metadata.st_mode) and metadata.st_nlink!=1:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
        if stat.S_ISREG(metadata.st_mode):size+=metadata.st_size
    if shutil.disk_usage(root).free<size+64*1024**2:raise ValueError('NATIVE_ARCHIVE_DISK_RESERVE')
    with tempfile.TemporaryDirectory(prefix='.nzp-install-',dir=root) as temporary:
        target=Path(temporary)/'project';target.mkdir();(target/'bin').mkdir()
        (target/'bin/nzp').write_text('# Root-owned reviewed NZ:P binary is selected by the agent.\n')
        for path in entries:
            metadata=path.lstat()
            if path.is_symlink() or not (stat.S_ISDIR(metadata.st_mode) or stat.S_ISREG(metadata.st_mode)):raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
            destination=target/path.relative_to(source)
            if path.is_dir():destination.mkdir(parents=True,exist_ok=True)
            else:destination.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(path,destination)
        (target/'nzp/nzp.rc').write_text('// Tyravex-managed dedicated startup.\nstuffcmds\n')
        (target/'README-TYRAVEX.txt').write_text('Native Linux NZ:P Vril server with the reviewed NDU starter map. Select MAP_NAME for a regular owner-uploaded BSP and its matching server data. This installation does not include or serve music/audio or a client download pack; players need a matching lawful NZ:P client. The panel owns the UDP allocation. config.cfg and autoexec.cfg are not executed automatically. Console commands and graceful SIGTERM/SIGINT are supplied by a small process-I/O adapter; game and client protocol code are unchanged. Root-owned engine sources, adapter, corrected cJSON, QuakeC corresponding source and original licenses are retained at /opt/tyravex/nzp/source. WebSocket/WebGL hosting and real player-join/load certification are outside this acceptance. Existing projects are never silently converted or overwritten.\n')
        empty();os.rename(target,project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)
if __name__=='__main__':
    try:install(json.loads(sys.argv[1]))
    except Exception:
        print('NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr);raise SystemExit(1)
