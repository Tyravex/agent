"""Keep owner rotations private while pinning all Holdfast network and player limits."""
import re,secrets

def configure_holdfast(recipe,base):
    invalid='STEAM_GAME_CONFIGURATION_INVALID'
    profile=recipe.get('selectedProfile') or 'nations'
    if profile not in ('nations','frontlines'):raise ValueError(invalid)
    name=os.environ.get('SERVER_NAME','Tyravex Holdfast')
    slots=os.environ.get('MAX_PLAYERS','8');port=os.environ.get('TYRAVEX_GAME_HOST_PORT','')
    join=os.environ.get('JOIN_PASSWORD','');admin=os.environ.get('ADMIN_PASSWORD','')
    region=os.environ.get('SERVER_REGION','europe')
    def integer(value,low,high):return re.fullmatch(r'[0-9]+',value) is not None and low<=int(value)<=high
    def credential(value):return re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}',value) is not None
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',name) is None or name!=name.strip()
            or not integer(slots,1,16) or not integer(port,1024,65534)
            or join and not credential(join) or admin and not credential(admin)
            or region not in ('europe','usa','usaeast','usawest','australia','china','japan','russia','southkorea','brazil')):
        raise ValueError(invalid)
    os.umask(0o077)
    # Each reviewed profile owns a separate file, so switching eras retains owner rotations.
    filename='tyravex-'+profile+'.txt'
    def update(previous):
        raw=previous.decode('utf-8-sig',errors='strict').replace('\r\n','\n')
        if any((ord(c)<32 and c not in '\t\n') or c in '\x7f\x85\u2028\u2029' for c in raw):raise ValueError(invalid)
        parsed=[];inside=False;seen=set();globals={};maps=0
        managed={'server_name':name,'server_region':region,'server_port':port,
                 'steam_query_port':str(int(port)+1),
                 'maximum_players':slots,'frontlines_mode':'true' if profile=='frontlines' else 'false'}
        reserved=set(managed)|{'server_password','server_admin_password','steam_communications_port'}
        for line in raw.splitlines():
            stripped=line.strip()
            if not stripped or stripped.startswith('#'):parsed.append((None,line,inside));continue
            if stripped=='!map_rotation start':
                if inside:raise ValueError(invalid)
                inside=True;seen=set();maps+=1;parsed.append((None,line,inside));continue
            if stripped=='!map_rotation end':
                if not inside:raise ValueError(invalid)
                inside=False;parsed.append((None,line,False));continue
            match=re.fullmatch(r'([A-Za-z_][A-Za-z0-9_]*)\s+(.+)',stripped)
            if match is None:raise ValueError(invalid)
            key,value=match[1].casefold(),match[2]
            # Imports could override pinned ports after this bounded file has been checked.
            if key=='import' or inside and key in reserved-{'maximum_players'}:raise ValueError(invalid)
            if key in reserved:
                if inside:
                    if key in seen:raise ValueError(invalid)
                    seen.add(key)
                else:
                    if key in globals:raise ValueError(invalid)
                    globals[key]=value
            if key.startswith(('server_autoshutdown_','server_autorestart_')):continue
            # The current dedicated build binds game and query only, not the legacy communications setting.
            if key=='steam_communications_port':continue
            parsed.append((key,line,inside))
        if inside:raise ValueError(invalid)
        old_admin=globals.get('server_admin_password','')
        managed['server_admin_password']=admin or (old_admin if credential(old_admin) else secrets.token_hex(24))
        # An empty join password explicitly opens the server; empty admin values never install a shared default.
        managed['server_password']=join
        if maps==0:
            if previous.strip():raise ValueError(invalid)
            map_name,mode=('countryside','FrontlinesOffensive') if profile=='frontlines' else ('PalisadeArena','ArmyBattlefield')
            parsed.extend([(None,'!map_rotation start',True),(None,'map_name '+map_name,True),
                           (None,'game_mode '+mode,True),(None,'game_type Standard',True),
                           (None,'round_time_minutes 30',True),(None,'minimum_players -1',True),
                           ('maximum_players','maximum_players '+slots,True),
                           (None,'faction_attacking '+('allied' if profile=='frontlines' else 'british'),True),
                           (None,'faction_defending '+('central' if profile=='frontlines' else 'french'),True),
                           (None,'!map_rotation end',False)])
        # Write enforced globals first; retain the order of every unrelated owner line and rotation.
        output=[key+' '+value for key,value in managed.items() if value]
        for key,line,scoped in parsed:
            if line.strip()=='!map_rotation start':
                output.extend([line,'maximum_players '+slots]);continue
            if key in managed:
                continue
            output.append(line)
        return ('\n'.join(output).rstrip()+'\n').encode('utf-8')
    _managed_file(base,['configs'],filename,update)
    # Logs and persistent moderation data are confined to ordinary in-volume directories.
    targets={'logs':('admin.log','players.log','score.log','chat.log','vac.log'),
             'state':('bannedplayers.txt','mutedchat.txt','mutedvoip.txt','micspammers.txt'),
             'logs_archive':()}
    for folder,names in targets.items():
        fd=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
        try:
            try:os.mkdir(folder,mode=0o700,dir_fd=fd)
            except FileExistsError:pass
            child=os.open(folder,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd)
            os.close(fd);fd=child
            for entry in names:
                try:check=os.open(entry,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=fd)
                except FileNotFoundError:continue
                try:
                    if not stat.S_ISREG(os.fstat(check).st_mode):raise ValueError(invalid)
                finally:os.close(check)
        finally:os.close(fd)
