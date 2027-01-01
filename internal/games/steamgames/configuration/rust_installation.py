"""Commit a private branch receipt only after Steam reports a complete matching installation."""
import os,re,secrets,stat,sys
branch=sys.argv[1]
if branch not in ('public','staging'):raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
parent=os.open('/app',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
try:
    project=os.open('project',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=parent)
    try:steam=os.open('steamapps',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=project)
    finally:os.close(project)
    try:fd=os.open('appmanifest_258550.acf',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=steam)
    finally:os.close(steam)
    with os.fdopen(fd,'rb') as stream:
        info=os.fstat(stream.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>131072:raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
        text=stream.read(131073).decode('utf-8-sig')
    # Steam may omit the public BetaKey, but staging must be positively identified.
    betas=re.findall(r'"BetaKey"\s*"([^"\r\n]*)"',text,re.I)
    if (branch=='staging' and not betas) or any(value!=branch for value in betas):raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    if re.findall(r'"appid"\s*"([0-9]+)"',text,re.I)!=['258550'] or re.findall(r'"StateFlags"\s*"([0-9]+)"',text,re.I)!=['4']:raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    builds=re.findall(r'"buildid"\s*"([0-9]{1,20})"',text,re.I)
    if len(builds)!=1 or int(builds[0])<1:raise SystemExit('STEAM_GAME_CONFIGURATION_INVALID')
    temporary='.rust-install-'+secrets.token_hex(12)
    fd=os.open(temporary,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=parent)
    try:
        with os.fdopen(fd,'wb') as stream:stream.write((branch+'\n').encode());stream.flush();os.fsync(stream.fileno())
        os.replace(temporary,'.rust-install-branch',src_dir_fd=parent,dst_dir_fd=parent);os.fsync(parent)
    finally:
        try:os.unlink(temporary,dir_fd=parent)
        except FileNotFoundError:pass
finally:os.close(parent)
