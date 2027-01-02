"""Parse bounded scalar settings; never execute an owner-supplied config script."""
import re
import shlex

ERROR='NATIVE_TEEWORLDS_CONFIGURATION_INVALID'
MODES={'dm','tdm','ctf','lms','lts'}
MAPS={'auto','dm1','ctf1'}
MANAGED={'sv_name','sv_port','sv_external_port','sv_max_clients','sv_player_slots',
         'sv_register','sv_map','sv_gametype','password','sv_rcon_password',
         'sv_rcon_mod_password','bindaddr','ec_bindaddr','ec_port','ec_password',
         'ec_output_level','logfile','debug'}
# Only ordinary scalar gameplay preferences are copied into executable config.
OWNER_INTS={'sv_scorelimit':(0,1000),'sv_timelimit':(0,1000),'sv_warmup':(0,1000),
            'sv_teambalance_time':(0,1000),'sv_spamprotection':(0,1),
            'sv_vote_kick':(0,1),'sv_vote_spectate':(0,1)}

def quote(value):
    if not isinstance(value,str) or any(ord(c)<32 or ord(c)==127 for c in value):
        raise ValueError(ERROR)
    return '"'+value.replace('\\','\\\\').replace('"','\\"')+'"'

def settings(values,port):
    if not isinstance(port,str) or re.fullmatch(r'[0-9]{4,5}',port) is None or str(int(port))!=port or not 1024<=int(port)<=65535:
        raise ValueError(ERROR)
    name=values.get('SERVER_NAME','Tyravex Test');maximum=values.get('MAX_PLAYERS','8')
    mode=values.get('GAME_MODE','dm');mapname=values.get('MAP_NAME','auto');password=values.get('JOIN_PASSWORD','')
    if (re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',name) is None
        or re.fullmatch(r'[0-9]{1,2}',maximum) is None or str(int(maximum))!=maximum or not 1<=int(maximum)<=16
        or mode not in MODES or mapname not in MAPS
        or (password and re.fullmatch(r'[A-Za-z0-9._~+/-]{12,31}',password) is None)):
        raise ValueError(ERROR)
    if mapname=='auto':mapname='ctf1' if mode=='ctf' else 'dm1'
    if mode=='ctf' and mapname!='ctf1':raise ValueError(ERROR)
    return {'sv_name':name,'sv_port':port,'sv_external_port':'0','sv_max_clients':maximum,
            'sv_player_slots':maximum,'sv_register':'0','sv_map':mapname,'sv_gametype':mode,
            'password':password,'bindaddr':'0.0.0.0'}

def parse_owner(raw):
    if not isinstance(raw,bytes) or len(raw)>65536:raise ValueError(ERROR)
    try:text=raw.decode('utf-8-sig',errors='strict')
    except UnicodeError as error:raise ValueError(ERROR) from error
    if '\0' in text or any(ord(c)<32 and c not in '\r\n\t' for c in text):raise ValueError(ERROR)
    preserved=[];safe={}
    for line in text.splitlines():
        try:parts=shlex.split(line,comments=True,posix=True)
        except ValueError as error:raise ValueError(ERROR) from error
        if not parts:preserved.append(line);continue
        key=parts[0].lower()
        if key in MANAGED:continue
        preserved.append(line)
        if key in OWNER_INTS or key=='sv_motd':
            if len(parts)!=2 or key in safe:raise ValueError(ERROR)
            value=parts[1]
            if key=='sv_motd':
                if len(value.encode('utf-8'))>899:raise ValueError(ERROR)
                if len(quote(value).encode('utf-8'))>900:raise ValueError(ERROR)
            else:
                if re.fullmatch(r'[0-9]{1,4}',value) is None or str(int(value))!=value:raise ValueError(ERROR)
                minimum,maximum=OWNER_INTS[key]
                if not minimum<=int(value)<=maximum:raise ValueError(ERROR)
            safe[key]=value
    return preserved,safe

def render(rows):
    raw=('\n'.join(key+' '+quote(value) for key,value in rows.items())+'\n').encode('utf-8')
    if len(raw)>65536:raise ValueError(ERROR)
    return raw

def transform_owner(raw,values,port):
    preserved,_=parse_owner(raw)
    result=('\n'.join(preserved)+'\n').encode('utf-8')+render(settings(values,port))
    if len(result)>65536:raise ValueError(ERROR)
    return result

def private_configuration(raw,values,port,credential):
    if re.fullmatch(r'[a-f0-9]{30}',credential) is None:raise ValueError(ERROR)
    _,safe=parse_owner(raw)
    safe.update(settings(values,port))
    safe.update({'sv_rcon_password':credential,'sv_rcon_mod_password':'',
                 'ec_bindaddr':'127.0.0.1','ec_port':port,'ec_password':credential,
                 'ec_output_level':'0','logfile':'','debug':'0'})
    return render(safe)
