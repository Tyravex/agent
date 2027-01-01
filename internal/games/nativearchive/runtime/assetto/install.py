"""Seed configuration only. Licensed game content must be supplied by the service owner."""
import json
import os
from pathlib import Path
import stat
import sys
import tempfile

SOURCE_SHA='db8b8acc55042609551779527365fdbbed2a8e10bffde317b9a232f96f0c049b'

def install(recipe,root=Path('/app'),runtime=Path('/opt/tyravex/assetto')):
    if recipe['id']!='assetto-server' or recipe['eggKey']!='tyravex.assetto.server' or recipe['artifact']['sha256']!=SOURCE_SHA or recipe['binary']!='bin/assetto':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    identity=runtime/'.tyravex-identity.json';info=identity.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>8192:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    data=json.loads(identity.read_bytes())
    if data['sourceCommit']!='28ee0bbc33447a21e8049cb41d412340113b5ee1' or data['yamlVersion']!='18.1.2' or data['runtimeFrameworkVersion']!='11.0.1':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
    project=root/'project'
    def empty():
        if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
    empty();os.umask(0o077)
    with tempfile.TemporaryDirectory(prefix='.assetto-install-',dir=root) as tmp:
        target=Path(tmp)/'project'
        for folder in ['bin','cfg','content/cars','content/tracks','logs','cache']:(target/folder).mkdir(parents=True,exist_ok=True)
        (target/'bin/assetto').write_text('# Root-owned AssettoServer is selected by the compiled agent.\n')
        (target/'cfg/server_cfg.ini').write_text('[SERVER]\nNAME=Tyravex AssettoServer\nCLIENT_SEND_INTERVAL_HZ=20\nLOOP_MODE=1\nSUN_ANGLE=6\n[PRACTICE]\nINFINITE=1\n[DYNAMIC_TRACK]\nSESSION_START=95\n[WEATHER_0]\nGRAPHICS=3_clear_type=15\nBASE_TEMPERATURE_AMBIENT=18\nBASE_TEMPERATURE_ROAD=6\nVARIATION_AMBIENT=2\nVARIATION_ROAD=1\n')
        (target/'cfg/entry_list.ini').write_text('[CAR_0]\nMODEL=abarth500\nSKIN=0_white\nAI=auto\n[CAR_1]\nMODEL=abarth500\nSKIN=0_white\nAI=auto\n')
        (target/'cfg/data_track_params.ini').write_text('[imola]\nNAME=Owner-provided track\nLATITUDE=0\nLONGITUDE=0\nTIMEZONE=UTC\n')
        (target/'cfg/extra.json').write_text('{"ServerDescription":"","AiParams":{}}\n')
        (target/'README-TYRAVEX.txt').write_text('Upload car data.acd and track server data exported from a legal Assetto Corsa installation. No game assets are bundled or downloaded. Match TRACK_NAME, TRACK_LAYOUT and cfg/entry_list.ini to your files. Update cfg/data_track_params.ini coordinates/timezone for the selected track. AI mode also needs owner-provided ai/fast_lane.ai or fast_lane.aip and AI=auto/fixed entries. Both modes require CSP and Content Manager clients. The panel owns ports, Steam verification, administrator password and plugin policy; cfg files are owner inputs, not the live snapshot. Empty environments install successfully but cannot start until content is supplied. This is a reviewed GPL source build, not the unmodified upstream release. See /opt/tyravex/assetto-source for corresponding sources, package locks, patch and GPL license.\n')
        (target/'.assetto-runtime.json').write_text(json.dumps(data,sort_keys=True)+'\n')
        empty();os.rename(target,project)
    print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)

if __name__=='__main__':
    try:install(json.loads(sys.argv[1]))
    except Exception:
        print('NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr);raise SystemExit(1)
