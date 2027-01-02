"""Launch the fixed .NET host with private managed configuration and no owner resources."""
from pathlib import Path
import os
from bounded_file import _managed_file
from configuration import transform_owner
from stdin_supervisor import supervise_application

def main():
    project=Path('/app/project');private=project.parent/'.native-ragecoop'
    values={key:os.environ.get(key,default) for key,default in {
        'SERVER_NAME':'Tyravex RAGECOOP','MAX_PLAYERS':'16',
        'DESCRIPTION':'','WELCOME_MESSAGE':'Welcome to this server!','SERVER_LANGUAGE':'English'}.items()}
    port=os.environ['TYRAVEX_GAME_HOST_PORT'];os.umask(0o077)
    _managed_file(project.parent,[private.name],'.tyravex',lambda _old:b'')
    captured=[]
    def owner(old):
        raw=transform_owner(old,values,port);captured.append(raw);return raw
    _managed_file(project,[],'Settings.xml',owner)
    _managed_file(private,[],'server.xml',lambda _old:captured[0])
    # Stock FreeRoam only: no owner DLL, downloaded client resource, updater,
    # public master registration or external virtual network runs implicitly.
    # The private state is outside the file API's project root.
    for parts in [['state'],['state','Resources','Client'],['state','Resources','Server'],['home']]:
        _managed_file(private,parts,'.tyravex',lambda _old:b'')
    os.environ.update(HOME=str(private/'home'),DOTNET_CLI_HOME=str(private/'home'),
        DOTNET_PROCESSOR_COUNT='1',DOTNET_CLI_TELEMETRY_OPTOUT='1')
    os.chdir(private/'state')
    raise SystemExit(supervise_application('/opt/tyravex/dotnet/dotnet',
        ['/opt/tyravex/ragecoop/RageCoop.Server.dll',str(private/'server.xml')],
        stop_command=b'shutdown',stop_aliases=(b'/shutdown',b'quit')))

if __name__=='__main__':main()
