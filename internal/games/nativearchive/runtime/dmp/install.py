"""Seed a new original DMP universe without placing executable code in editable files."""
import json
import os
from pathlib import Path
import stat
import sys
import tempfile
import time

SOURCE_SHA='1a18462e794a088744257ad63f22e768628c5dac889e524cd24ffa00792d6db7'
def install(recipe,root=Path('/app'),source=Path('/opt/tyravex/dmp')):
    if recipe['id']!='dmp' or recipe['eggKey']!='tyravex.kerbal.darkmultiplayer' or recipe['artifact']['sha256']!=SOURCE_SHA or recipe['binary']!='bin/dmp':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    identity=source/'.tyravex-identity.json';metadata=identity.lstat()
    if not stat.S_ISREG(metadata.st_mode) or metadata.st_nlink!=1 or metadata.st_size>8192:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    data=json.loads(identity.read_bytes())
    if data['sourceCommit']!='dfb2befda106207c985b0033f98215c1a1d1b205' or data['targetFramework']!='net10.0' or data['messageLimitBytes']!=8*1024**2:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    config=json.loads((source/'DMPServer.runtimeconfig.json').read_bytes())
    if config['runtimeOptions']['tfm']!='net10.0':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    project=root/'project'
    def empty():
        if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    empty();os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix='.dmp-install-',dir=root) as temporary:
        target=Path(temporary)/'project'
        for name in ['bin','Config','Universe','logs']:(target/name).mkdir(parents=True,exist_ok=True)
        (target/'bin/dmp').write_text('# Root-owned DMP runtime selected by the compiled agent.\n',encoding='utf-8')
        (target/'Config/Settings.txt').write_text('# Optional DMP settings; Tyravex owns ports, address, HTTP and selected game options.\ncheats=False\nlogLevel=INFO\nuseUTCTimeInLog=True\n',encoding='utf-8')
        clock=621355968000000000+int(time.time()*10000000)
        (target/'Universe/subspace.txt').write_text('0\n'+str(clock)+'\n100\n1\n',encoding='utf-8')
        (target/'.dmp-runtime.json').write_text(json.dumps(data,sort_keys=True)+'\n',encoding='utf-8')
        empty();os.rename(target,project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)

if __name__=='__main__':
    try:install(json.loads(sys.argv[1]))
    except Exception:
        print('NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr);raise SystemExit(1)
