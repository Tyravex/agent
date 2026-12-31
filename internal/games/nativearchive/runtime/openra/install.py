"""Atomically copy the root-owned, reviewed OpenRA build into an empty service volume."""
import json, os, shutil, stat, sys, tempfile
from pathlib import Path

SOURCE=Path('/opt/tyravex/openra')
SHA256='72d51efe388542954caccec90309a044564ebe7811b9acdfaef904400f11ea16'

def install(recipe,root=Path('/app'),source=SOURCE):
    if (recipe['id']!='openra' or recipe['artifact']['sha256']!=SHA256
            or recipe['binary']!='bin/OpenRA.Server.dll'):
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    project=root/'project'
    def empty():
        if project.exists() and (project.is_symlink() or not project.is_dir() or any(project.iterdir())):
            raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    empty()
    marker=source/'.tyravex-openra-source.json'
    if marker.is_symlink() or marker.stat().st_size>4096:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    metadata=json.loads(marker.read_text(encoding='utf-8'))
    if metadata!={'version':'playtest-20261026','sha256':SHA256,'bytes':36820794}:
        raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    entries=list(source.rglob('*'))
    if len(entries)>6000:raise ValueError('NATIVE_ARCHIVE_ENTRY_LIMIT')
    total=0
    with tempfile.TemporaryDirectory(prefix='.openra-install-',dir=root) as temporary:
        target=Path(temporary)/'project';target.mkdir(mode=0o755)
        for path in entries:
            mode=path.lstat()
            relative=path.relative_to(source)
            if path.is_symlink() or not(stat.S_ISDIR(mode.st_mode) or stat.S_ISREG(mode.st_mode)):
                raise ValueError('NATIVE_ARCHIVE_TYPE_INVALID')
            destination=target/relative
            if path.is_dir():destination.mkdir(parents=True,exist_ok=True)
            else:
                total+=mode.st_size
                if total>256*1024**2:raise ValueError('NATIVE_ARCHIVE_UNPACK_LIMIT')
                destination.parent.mkdir(parents=True,exist_ok=True)
                with path.open('rb') as inp,destination.open('xb') as out:shutil.copyfileobj(inp,out,65536)
                os.chmod(destination,0o644)
        for name in ['OpenRA.Server.dll','OpenRA.Game.dll','OpenRA.Mods.Common.dll','OpenRA.Mods.Cnc.dll','OpenRA.Mods.D2k.dll']:
            binary=target/'bin'/name
            with binary.open('rb') as inp:
                if inp.read(2)!=b'MZ':raise ValueError('NATIVE_ARCHIVE_BINARY_MISSING')
        empty();os.rename(target,project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)

if __name__=='__main__':
    try:install(json.loads(sys.argv[1]))
    except Exception as error:
        print(str(error) if isinstance(error,ValueError) and str(error).startswith('NATIVE_') else 'NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr)
        raise SystemExit(1)
