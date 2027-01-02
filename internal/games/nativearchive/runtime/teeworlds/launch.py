"""Start the immutable server with bounded owner preferences and managed allocation."""
from pathlib import Path
import os
import re
import secrets
from bounded_file import _managed_file
from configuration import private_configuration,transform_owner
from supervisor import supervise

def main():
    base=Path('/app/project');private=base.parent/'.native-teeworlds'
    values={key:os.environ.get(key,default) for key,default in {
        'SERVER_NAME':'Tyravex Test','MAX_PLAYERS':'8','GAME_MODE':'dm',
        'MAP_NAME':'auto','JOIN_PASSWORD':''}.items()}
    port=os.environ['TYRAVEX_GAME_HOST_PORT'];os.umask(0o077)
    _managed_file(base.parent,[private.name],'.tyravex',lambda _old:b'')
    retained=[]
    def private_secret(old):
        if old:
            text=old.decode('ascii',errors='strict')
            if re.fullmatch(r'[a-f0-9]{30}',text) is None:raise ValueError('TEE_PRIVATE_STATE_INVALID')
        else:text=secrets.token_hex(15)
        retained.append(text);return text.encode('ascii')
    _managed_file(private,[],'console-key',private_secret)
    owner=[]
    def owner_config(old):
        value=transform_owner(old,values,port);owner.append(value);return value
    _managed_file(base,[],'server.cfg',owner_config)
    _managed_file(private,['state'],'managed.cfg',lambda _old:private_configuration(owner[0],values,port,retained[0]))
    # Upstream automatic config lookup resolves this controlled first path before
    # any owner file; arbitrary owner command scripts are never executed on start.
    _managed_file(private,['state'],'autoexec.cfg',lambda _old:b'# Managed automatic configuration\n')
    # Only private state and fixed map data are searched. Owner uploads are not engine inputs:
    # upstream 0.7.5 still has advisories for crafted maps and bundled clients.
    storage=b'add_path /app/.native-teeworlds/state\nadd_path /opt/tyravex/teeworlds/data\n'
    _managed_file(private,[],'storage.cfg',lambda _old:storage)
    for parts in [['home'],['state','demos','auto'],['state','dumps'],['state','configs']]:
        _managed_file(private,parts,'.tyravex',lambda _old:b'')
    os.environ.update(HOME=str(private/'home'),XDG_DATA_HOME=str(private/'home/data'),XDG_CONFIG_HOME=str(private/'home/config'))
    os.chdir(private)
    raise SystemExit(supervise('/opt/tyravex/teeworlds/teeworlds_srv',['-f','managed.cfg'],int(port),retained[0]))

if __name__=='__main__':main()
