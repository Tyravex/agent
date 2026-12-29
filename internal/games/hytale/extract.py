# Validate the complete archive before writing anything into the owned service volume.
import os, pathlib, stat, tempfile, zipfile, shutil
archive='/app/.hytale/game.zip'
target=pathlib.Path('/app/project')
with zipfile.ZipFile(archive) as z:
    entries=z.infolist()
    limit=min(32*1024**3,int(os.environ['TYRAVEX_DISK_MB'])*1024**2)
    if len(entries)>100000 or sum(i.file_size for i in entries)+os.path.getsize(archive)>limit: raise SystemExit('HYTALE_ARCHIVE_INVALID')
    names=set()
    for i in entries:
        path=pathlib.PurePosixPath(i.filename)
        if not i.filename or '\\' in i.filename or path.is_absolute() or any(p in ('.','..') for p in i.filename.rstrip('/').split('/')) or i.filename in names or stat.S_ISLNK(i.external_attr>>16): raise SystemExit('HYTALE_ARCHIVE_INVALID')
        names.add(i.filename)
        if not i.is_dir() and (target/path).exists(): raise SystemExit('HYTALE_EXISTING_FILES_REQUIRE_REINSTALL_PLAN')
        if path.parts[0] not in ('Server','Assets.zip','start.sh','start.bat'): continue
        current=target
        for part in path.parts:
            current=current/part
            if current.is_symlink(): raise SystemExit('HYTALE_ARCHIVE_INVALID')
    if 'Server/HytaleServer.jar' not in names or 'Assets.zip' not in names: raise SystemExit('HYTALE_ARCHIVE_INVALID')
    with tempfile.TemporaryDirectory(prefix='extract-',dir='/app/.hytale') as staging:
        for i in entries:
            path=pathlib.PurePosixPath(i.filename)
            if path.parts[0] not in ('Server','Assets.zip'): continue
            dest=pathlib.Path(staging)/path
            if i.is_dir(): dest.mkdir(parents=True,exist_ok=True); continue
            dest.parent.mkdir(parents=True,exist_ok=True)
            with z.open(i) as source, open(dest,'xb') as out: shutil.copyfileobj(source,out,1024*1024)
        # A first installation must not overwrite an existing world or user configuration.
        for directory, _, files in os.walk(staging):
            for name in files:
                source=pathlib.Path(directory)/name
                dest=target/source.relative_to(staging)
                dest.parent.mkdir(parents=True,exist_ok=True)
                if dest.exists(): raise SystemExit('HYTALE_EXISTING_FILES_REQUIRE_REINSTALL_PLAN')
                os.replace(source,dest)
