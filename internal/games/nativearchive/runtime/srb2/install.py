"""Seed the reviewed headless SRB2 data set into a fresh, empty service project."""
import hashlib,json,os,shutil,stat,sys,tempfile
from pathlib import Path

ENGINE='8701ef41f617c06e23a7b8ccd2199c160c5d1dd1'
SOURCE_SHA='ae26eeb4baad7d1d74b78bb789c8ea51d7fc42ff982c1b74e243a7ae2304dade'
def install(recipe,root=Path('/app'),runtime=Path('/opt/tyravex/srb2')):
    if recipe['id']!='srb2' or recipe['eggKey']!='tyravex.srb2.server' or recipe['artifact']['sha256']!=SOURCE_SHA or recipe['binary']!='bin/srb2':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    identity=runtime/'.tyravex-identity.json';info=identity.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>128*1024:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    data=json.loads(identity.read_bytes())
    if data['sourceCommit']!=ENGINE or data['sourceZip']['sha256']!=SOURCE_SHA:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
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
    with tempfile.TemporaryDirectory(prefix='.srb2-install-',dir=root) as temporary:
        target=Path(temporary)/'project';target.mkdir();(target/'bin').mkdir()
        (target/'bin/srb2').write_text('# Root-owned reviewed SRB2 binary is selected by the agent.\n')
        for path in entries:
            metadata=path.lstat()
            if path.is_symlink() or not (stat.S_ISDIR(metadata.st_mode) or stat.S_ISREG(metadata.st_mode)):raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
            destination=target/path.relative_to(source)
            if path.is_dir():destination.mkdir(parents=True,exist_ok=True)
            else:destination.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(path,destination)
        (target/'README-TYRAVEX.txt').write_text('Native SRB2 dedicated server. Original non-music assets, GPL engine source and third-party notices are retained in the runtime image. The panel owns the UDP allocation; game data and owner files remain on this volume. Console quit saves configuration; Kill may lose state. No player-join or capacity claim.\n')
        empty();os.rename(target,project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)
if __name__=='__main__':
    try:install(json.loads(sys.argv[1]))
    except Exception:
        print('NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr);raise SystemExit(1)
