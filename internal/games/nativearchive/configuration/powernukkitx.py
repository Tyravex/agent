"""Bounded YAML transformation for the pinned Bedrock/NetherNet server."""
import math
import os
import stat
import yaml


def _pnx_load(previous):
    text = previous.decode('utf-8-sig') if previous else '{}'
    # Inspect before construction: neither aliases nor nested documents may
    # multiply memory use or provide another interpretation of managed keys.
    depth = count = 0
    for event in yaml.parse(text, Loader=yaml.SafeLoader):
        count += 1
        if count > 12000 or isinstance(event, yaml.AliasEvent) or getattr(event, 'anchor', None) or getattr(event, 'tag', None):
            raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        if isinstance(event, (yaml.MappingStartEvent, yaml.SequenceStartEvent)):
            depth += 1
            if depth > 16:raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        if isinstance(event, (yaml.MappingEndEvent, yaml.SequenceEndEvent)):depth -= 1

    class Loader(yaml.SafeLoader):
        pass
    def mapping(loader,node):
        result={};seen=set()
        for key_node,value_node in node.value:
            key=loader.construct_object(key_node,deep=True)
            if not isinstance(key,str) or key.casefold() in seen or key=='<<':
                raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
            seen.add(key.casefold());result[key]=loader.construct_object(value_node,deep=True)
        return result
    Loader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG,mapping)
    value=yaml.load(text,Loader=Loader)
    def validate(item):
        if item is None or isinstance(item,(str,bool,int)):return
        if isinstance(item,float) and math.isfinite(item):return
        if isinstance(item,list):
            for child in item:validate(child)
            return
        if isinstance(item,dict):
            for child in item.values():validate(child)
            return
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    validate(value)
    if not isinstance(value,dict):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    return value


def configure_powernukkitx(base,directory,values,port):
    if values.get('ACCEPT_LICENSE')!='true':
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    name=values['SERVER_NAME']
    if not name.strip() or any(ord(c)<32 or ord(c)==127 or c in '\x85\u2028\u2029' for c in name):
        raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    def update(previous):
        value=_pnx_load(previous)
        for section in ('settings','network-settings','misc-settings'):
            if section not in value:value[section]={}
            if not isinstance(value[section],dict):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
        settings=value['settings']
        settings.update(ip='0.0.0.0',port=int(port),maxPlayers=int(values['MAX_PLAYERS']),motd=name,autoSave=True,xboxAuth=True)
        settings.pop('enableMetrics',None)
        value['misc-settings']['enableMetrics']=False
        # Replace alternate signalling backends, ephemeral ports and external
        # discovery inputs. Owner worlds/gameplay/player settings remain intact.
        network=value['network-settings'];network['enableQuery']=False
        network['nethernet']={'signalingMode':'builtin','signalingPort':int(port),'udpPort':int(port),'ice-servers':[],
            'stun-servers':[],'advertise-addresses':[],'trusted-proxies':[],'proxyProtocol':False,
            'identityFile':'keys/identity.pem','identityDomain':'','nativeLogLevel':'WARN'}
        return yaml.safe_dump(value,allow_unicode=True,sort_keys=False).encode('utf-8')
    # Keep the vendor's persisted identity intact, but reject linked or special
    # files before Java can follow them. Never print or parse private-key bytes.
    _managed_file(directory,['keys'],'.tyravex',lambda _old:b'')
    descriptor=os.open(directory/'keys',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        try:key=os.open('identity.pem',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=descriptor)
        except FileNotFoundError:key=None
        if key is not None:
            try:
                info=os.fstat(key)
                if not stat.S_ISREG(info.st_mode) or info.st_size>16384:
                    raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
                os.fchmod(key,0o600)
            finally:os.close(key)
    finally:os.close(descriptor)
    _managed_file(directory,[],'pnx.yml',update)
    _managed_file(base.parent,['.native-powernukkitx','tmp'],'.tyravex',lambda _old:b'')
    # Native libraries require an executable extraction directory. The general
    # /tmp mount stays noexec; identity/worlds stay on the private service volume.
    os.umask(0o077)
