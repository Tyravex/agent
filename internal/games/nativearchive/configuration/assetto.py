"""Derive immutable-allocation AssettoServer settings from bounded owner data."""
import configparser
import io
import json
import os
import re
import secrets
import stat
import struct
import zipfile


def assetto_read(base, parts, limit=131072):
    descriptors=[]
    try:
        fd=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW);descriptors.append(fd)
        for component in parts[:-1]:
            fd=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=fd);descriptors.append(fd)
        fd=os.open(parts[-1],os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=fd);descriptors.append(fd)
        info=os.fstat(fd)
        if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_size>limit:raise ValueError('NATIVE_ASSETTO_CONTENT_INVALID')
        raw=os.read(fd,limit+1)
        if len(raw)>limit:raise ValueError('NATIVE_ASSETTO_CONTENT_INVALID')
        return raw
    finally:
        for fd in reversed(descriptors):os.close(fd)


def assetto_ini(raw):
    parser=configparser.ConfigParser(interpolation=None,strict=True,empty_lines_in_values=False)
    parser.optionxform=str;parser.read_string(raw.decode('utf-8-sig'))
    if parser.defaults():raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
    for section in parser.sections():
        if not re.fullmatch(r'[A-Za-z0-9_.-]{1,100}',section):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        names=[key.casefold() for key in parser[section]]
        if len(set(names))!=len(names):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        for key,value in parser[section].items():
            if not re.fullmatch(r'[A-Za-z0-9_]{1,80}',key) or any(ord(c)<32 or ord(c)==127 for c in value):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
    return parser


def assetto_ini_bytes(parser):
    output=io.StringIO();parser.write(output,space_around_delimiters=False);return output.getvalue().encode()


def assetto_lane(raw):
    if len(raw)<8:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
    version,count=struct.unpack_from('<ii',raw)
    if not 2<=count<=200000:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
    if version==-1 and len(raw)==8+20*count:return
    if version==7 and len(raw)>=20+92*count and struct.unpack_from('<i',raw,16+20*count)[0]==count:return
    raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')


def assetto_lane_package(raw):
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        entries=archive.infolist();seen=set();lanes=0
        if len(entries)>128 or sum(e.file_size for e in entries)>64*1024**2:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
        for item in entries:
            if item.filename in seen or not re.fullmatch(r'[A-Za-z0-9_.-]{1,100}',item.filename) or '..' in item.filename or stat.S_ISLNK(item.external_attr>>16):raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
            seen.add(item.filename)
            if item.filename.endswith('.ai'):
                if item.file_size>20*1024**2:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
                assetto_lane(archive.read(item));lanes+=1
            elif item.filename!='config.yml' or item.file_size>131072:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
        if not lanes:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')


def configure_assetto(base,values,port):
    """Owner imports contain game data, never the executable or administrative network policy."""
    identifier=r'[A-Za-z0-9][A-Za-z0-9_-]{0,79}'
    if (not re.fullmatch(identifier,values['TRACK_NAME']) or values['TRACK_LAYOUT'] and not re.fullmatch(identifier,values['TRACK_LAYOUT'])
            or not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME'])
            or values['JOIN_PASSWORD'] and not re.fullmatch(r'[A-Za-z0-9._~+/-]{12,64}',values['JOIN_PASSWORD'])
            or values['ASSETTO_MODE'] not in ('FREEROAM','AI') or values['REGISTER_TO_LOBBY'] not in ('true','false')
            or not re.fullmatch(r'[0-9]+',values['MAX_PLAYERS']) or not 1<=int(values['MAX_PLAYERS'])<=64
            or not re.fullmatch(r'[0-9]+',str(port)) or not 1024<=int(port)<=65534):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    os.umask(0o077)
    private=base.parent/'.native-assetto';captured={}
    def key(previous):
        if previous and not re.fullmatch(rb'[a-f0-9]{64}',previous):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        value=previous or secrets.token_hex(32).encode();captured['admin']=value.decode();return value
    _managed_file(base.parent,['.native-assetto'],'admin.key',key)
    try:
        server=assetto_ini(assetto_read(base,['cfg','server_cfg.ini']))
        entries=assetto_ini(assetto_read(base,['cfg','entry_list.ini']))
        track_params=assetto_read(base,['cfg','data_track_params.ini'])
        extra=json.loads(assetto_read(base,['cfg','extra.json'],32768))
        if type(extra) is not dict or set(extra)-{'ServerDescription','AiParams'}:raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        description=extra.get('ServerDescription','')
        if type(description) is not str or len(description.encode())>256 or any(ord(c)<32 for c in description):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        ai=extra.get('AiParams',{})
        if type(ai) is not dict or set(ai)-{'MaxSpeedKph','LaneWidthMeters','TrafficDensity','TwoWayTraffic'}:raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        for name,low,high in [('MaxSpeedKph',1,150),('LaneWidthMeters',2,6),('TrafficDensity',0.1,1)]:
            if name in ai and (type(ai[name]) not in (int,float) or not low<=ai[name]<=high):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        if 'TwoWayTraffic' in ai and type(ai['TwoWayTraffic']) is not bool:raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        if 'SERVER' not in server or not entries.sections() or len(entries.sections())>64 or len(entries.sections())<int(values['MAX_PLAYERS']):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
        has_ai=False
        for index,section in enumerate(entries.sections()):
            if section!='CAR_'+str(index):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
            row=entries[section];model=row.get('MODEL','');skin=row.get('SKIN','')
            if not re.fullmatch(identifier,model) or skin and not re.fullmatch(identifier,skin):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
            if row.get('FIXED_SETUP',''):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
            # The opaque car checksum file is read by the native server. It is not downloaded or reconstructed here.
            if not assetto_read(base,['content','cars',model,'data.acd'],64*1024**2):raise ValueError('NATIVE_ASSETTO_CONTENT_REQUIRED')
            mode=row.get('AI','none')
            if mode not in ('none','auto','fixed'):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
            has_ai=has_ai or mode in ('auto','fixed');row['AI']=mode if values['ASSETTO_MODE']=='AI' else 'none'
        track=['content','tracks',values['TRACK_NAME']]+([values['TRACK_LAYOUT']] if values['TRACK_LAYOUT'] else [])
        assetto_read(base,track+['data','surfaces.ini'])
        if values['ASSETTO_MODE']=='AI':
            if not has_ai or int(values['MAX_PLAYERS'])<2:raise ValueError('NATIVE_ASSETTO_AI_CONTENT_REQUIRED')
            # At least one owner-provided lane is necessary; the native parser validates its actual format.
            try:lane=assetto_read(base,track+['ai','fast_lane.aip'],64*1024**2)
            except FileNotFoundError:assetto_lane(assetto_read(base,track+['ai','fast_lane.ai'],20*1024**2))
            else:assetto_lane_package(lane)
        if values['TRACK_NAME'] not in assetto_ini(track_params):raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
    except FileNotFoundError:
        raise ValueError('NATIVE_ASSETTO_CONTENT_REQUIRED') from None
    settings=server['SERVER']
    managed={'NAME':values['SERVER_NAME'],'PASSWORD':values['JOIN_PASSWORD'],'ADMIN_PASSWORD':captured['admin'],
                       'UDP_PORT':str(port),'TCP_PORT':str(port),'HTTP_PORT':str(int(port)+1),
                       'TRACK':values['TRACK_NAME'],'CONFIG_TRACK':values['TRACK_LAYOUT'],'MAX_CLIENTS':values['MAX_PLAYERS'],
                       'REGISTER_TO_LOBBY':'1' if values['REGISTER_TO_LOBBY']=='true' else '0',
                       'UDP_PLUGIN_ADDRESS':'','UDP_PLUGIN_LOCAL_PORT':'0','WELCOME_MESSAGE':''}
    for name in list(settings):
        if name.upper() in managed:del settings[name]
    for name,value in managed.items():settings[name]=value
    safe_extra={'UseSteamAuth':True,'EnableACProSupport':False,'EnableAi':values['ASSETTO_MODE']=='AI','EnableUPnP':False,
                'EnablePlugins':[],'EnableLegacyPluginInterface':False,'RedactIpAddresses':True,'RconPort':0,
                'ServerDescription':description,'AiParams':{**ai,'MaxPlayerCount':max(1,int(values['MAX_PLAYERS'])-1),'AutoAssignTrafficCars':False}}
    # JSON is a YAML subset. No user-authored YAML tags, plugins, credentials, bind settings or log sinks are accepted.
    for filename,raw in [('server_cfg.ini',assetto_ini_bytes(server)),('entry_list.ini',assetto_ini_bytes(entries)),('extra_cfg.yml',(json.dumps(safe_extra,allow_nan=False)+'\n').encode())]:
        _managed_file(base.parent,['.native-assetto','cfg'],filename,lambda _,raw=raw:raw)
    for name in ['logs','cache']: _managed_file(base,[name],'.tyravex',lambda _:b'')
    for name in ['admins.txt','blacklist.txt','whitelist.txt']:_managed_file(base,[],name,lambda raw:raw)
    _managed_file(base.parent,['.native-assetto','.steam','sdk64'],'.tyravex',lambda _:b'')
    link=private/'.steam/sdk64/steamclient.so';target='/opt/tyravex/assetto/steamclient.so'
    if link.is_symlink():
        if os.readlink(link)!=target:raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
    elif link.exists():raise ValueError('NATIVE_ASSETTO_CONFIGURATION_INVALID')
    else:link.symlink_to(target)
    os.environ.update(HOME=str(private),LD_LIBRARY_PATH='/opt/tyravex/assetto',CACHE_DIRECTORY=str(base/'cache'),LOGS_DIRECTORY=str(base/'logs'),DOTNET_BUNDLE_EXTRACT_BASE_DIR='/tmp/.net',DOTNET_PROCESSOR_COUNT='2',DOTNET_CLI_TELEMETRY_OPTOUT='1')
    return ['-c',str(private/'cfg/server_cfg.ini'),'-e',str(private/'cfg/entry_list.ini')]


def launch_assetto(base,values,port):
    try:
        arguments=configure_assetto(base,values,port)
    except Exception as error:
        if str(error) in ('NATIVE_ASSETTO_CONTENT_REQUIRED','NATIVE_ASSETTO_AI_CONTENT_REQUIRED','NATIVE_ASSETTO_CONFIGURATION_INVALID','NATIVE_ASSETTO_CONTENT_INVALID'):
            print(str(error),file=sys.stderr)
        raise
    os.execv('/opt/tyravex/assetto/AssettoServer',['/opt/tyravex/assetto/AssettoServer',*arguments])
