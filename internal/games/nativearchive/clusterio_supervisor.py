"""Own one local Clusterio stack; native authentication never becomes a public log."""
import json,os,pathlib,re,signal,ssl,stat,subprocess,time,urllib.request

_CLUSTERIO_PERMISSIONS=(
 'core.control.connect','core.instance.get','core.instance.list','core.instance.subscribe',
 'core.instance.save.list','core.instance.save.subscribe','core.instance.save.download',
 'core.mod_pack.get','core.mod_pack.list','core.mod_pack.subscribe','core.mod.get','core.mod.list',
)


def _clusterio_existing_world(base):
    # Hold every parent descriptor: a missing/linked world never triggers automatic replacement.
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        for component in ('instances','Managed Factorio','saves'):
            child=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=directory);os.close(directory);directory=child
        descriptor=os.open('world.zip',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=directory)
        with os.fdopen(descriptor,'rb') as stream:
            info=os.fstat(stream.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or not 128<info.st_size<=4294967296 or stream.read(4)!=b'PK\x03\x04':raise ValueError('CLUSTERIO_WORLD_REQUIRES_RECOVERY')
    finally:os.close(directory)


def _clusterio_saves_projection(base,core,initial=False):
    # Only the private runtime points outward to public world files, never the reverse.
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        for component in ('instances','Managed Factorio','saves'):
            try:os.mkdir(component,mode=0o700,dir_fd=directory)
            except FileExistsError:pass
            child=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=directory);os.close(directory);directory=child
    finally:os.close(directory)
    source=core/'instances/Managed Factorio/saves';target=base/'instances/Managed Factorio/saves'
    expected=os.path.relpath(target,source.parent)
    if initial:
        if source.is_symlink():raise ValueError('CLUSTERIO_WORLD_REQUIRES_RECOVERY')
        if source.exists():
            if not source.is_dir() or any(source.iterdir()):raise ValueError('CLUSTERIO_WORLD_REQUIRES_RECOVERY')
            source.rmdir()
        source.symlink_to(expected,target_is_directory=True)
    elif not source.is_symlink() or os.readlink(source)!=expected:raise ValueError('CLUSTERIO_WORLD_REQUIRES_RECOVERY')

def supervise_clusterio(base,values,port):
    os.umask(0o077)
    if not re.fullmatch(r'[A-Za-z0-9][A-Za-z0-9 ._()-]{0,63}',values['SERVER_NAME']):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    if values['LAN_ONLY']=='false' and (not values['FACTORIO_USERNAME'] or not values['FACTORIO_TOKEN']):raise ValueError('NATIVE_GAME_CONFIGURATION_INVALID')
    distribution=pathlib.Path('/opt/tyravex/clusterio');node=distribution/'node-v24.24.0-linux-x64/bin/node';app=distribution/'app'
    core=base.parent/'.native-clusterio';initial=not core.exists()
    _managed_file(base.parent,['.native-clusterio'],'plugins.json',lambda _old:b'[]\n')
    def private_json(path):
        fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK)
        with os.fdopen(fd,'rb') as stream:
            info=os.fstat(stream.fileno())
            if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_mode&0o077 or info.st_size>131072:raise ValueError('CLUSTERIO_PRIVATE_STATE_INVALID')
            return json.loads(stream.read(131073))
    marker=core/'installation.json'
    if initial:_managed_file(core,[],'installation.json',lambda _old:b'{"schema":1,"phase":"initializing"}\n')
    elif private_json(marker)!={'schema':1,'phase':'complete'}:raise ValueError('CLUSTERIO_INITIALIZATION_REQUIRES_RECOVERY')
    certificate=core/'tls-certificate.pem';key=core/'tls-private-key.pem'
    if initial:
        subprocess.run(['/usr/bin/openssl','req','-x509','-newkey','ec','-pkeyopt','ec_paramgen_curve:prime256v1','-nodes','-days','365','-subj','/CN=localhost','-addext','subjectAltName=DNS:localhost,IP:127.0.0.1','-keyout',str(key),'-out',str(certificate)],check=True,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL,timeout=20)
    for private in (certificate,key):
        info=private.lstat()
        if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_mode&0o077 or info.st_size>16384:raise ValueError('CLUSTERIO_TLS_STATE_INVALID')
    tls=ssl.create_default_context(cafile=str(certificate))
    environment=dict(os.environ,PATH=str(node.parent)+':'+os.environ['PATH'],HOME=str(core),NODE_ENV='production',NODE_EXTRA_CA_CERTS=str(certificate),TYRAVEX_GAME_HOST_PORT=str(port))
    for environment_key in ('NODE_OPTIONS','NODE_PATH'):environment.pop(environment_key,None)
    children=[];logs=[];stopping=False;success=False;operation='initialization'
    def stop_requested(_signal,_frame):
        nonlocal stopping
        stopping=True
    previous={sig:signal.signal(sig,stop_requested) for sig in (signal.SIGTERM,signal.SIGINT)}
    def command(package,*arguments):
        return [str(node),str(app/f'node_modules/@clusterio/{package}/dist/node/{package}.js'),'--config',str(core/f'config-{package}.json'),'--plugin-list',str(core/'plugins.json'),'--log-level','error' if package=='ctl' else 'none',*arguments]
    def call(package,*arguments,timeout=60):
        nonlocal operation
        operation=package+':'+(':'.join(arguments[:3]) if arguments and arguments[0] in ('config','--create-config','instance') else arguments[0])
        # Capture both streams: pairing URLs, tokens and native errors remain private.
        result=subprocess.run(command(package,*arguments),cwd=core,env=environment,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=timeout)
        if result.returncode:
            _managed_file(core,[],'operation-error.log',lambda _old:result.stdout[-65536:])
            raise ValueError('CLUSTERIO_NATIVE_OPERATION_FAILED')
        if len(result.stdout)>131072:raise ValueError('CLUSTERIO_NATIVE_RESPONSE_LIMIT')
        return result.stdout
    def ctl(*args,timeout=60):return call('ctl',*args,timeout=timeout)
    def config(package,key,value):call(package,'--create-config','config','set',key,str(value))
    def disable_plaintext():
        def force(old):
            data=json.loads(old);data['controller.http_port']=0;return json.dumps(data).encode()
        _managed_file(core,[],'config-controller.json',force)
    def start(package):
        if package=='controller':disable_plaintext()
        stream=(core/f'{package}.log').open('wb');logs.append(stream)
        child=subprocess.Popen(command(package,'run'),cwd=core,env=environment,stdout=stream,stderr=subprocess.STDOUT);children.append((package,child));return child
    def finish(child):
        if child.poll() is None:child.send_signal(signal.SIGINT)
        if child.wait(timeout=45)!=0:raise ValueError('CLUSTERIO_NATIVE_STOP_FAILED')
    def wait_controller(child):
        deadline=time.monotonic()+45
        while time.monotonic()<deadline and not stopping:
            if child.poll() is not None:raise ValueError('CLUSTERIO_CONTROLLER_EXITED')
            try:
                with urllib.request.urlopen(f'https://127.0.0.1:{int(port)+1}/',context=tls,timeout=2) as response:
                    if response.status==200:return
            except Exception:pass
            time.sleep(.25)
        raise ValueError('CLUSTERIO_CONTROLLER_TIMEOUT')
    def wait_host(child):
        deadline=time.monotonic()+45;approved=set()
        while time.monotonic()<deadline and not stopping:
            if child.poll() is not None:raise ValueError('CLUSTERIO_HOST_EXITED')
            hosts=json.loads(ctl('--output','json','host','list'))
            connected=[h for h in hosts if h.get('connected') and not h.get('isDeleted')]
            if len(connected)==1 and connected[0]['name']=='Tyravex local host':return connected[0]['id']
            if len(connected)>1:raise ValueError('CLUSTERIO_FOREIGN_HOST')
            if initial:
                pending=json.loads(ctl('--output','json','host','pending'))
                candidates=[h for h in pending if h['name']=='Tyravex local host' and h['version']=='2.1.2' and h['remoteAddress'] in ('127.0.0.1','::1','::ffff:127.0.0.1') and not h.get('isDeleted') and h['code'] not in approved]
                if len(candidates)>1:raise ValueError('CLUSTERIO_PAIRING_NOT_UNIQUE')
                if candidates:ctl('host','approve',candidates[0]['code']);approved.add(candidates[0]['code'])
            time.sleep(.5)
        raise ValueError('CLUSTERIO_HOST_TIMEOUT')
    game_started=False
    try:
        for key,value in [('controller.name',values['SERVER_NAME']),('controller.http_port','0'),('controller.https_port',int(port)+1),('controller.tls_certificate',str(certificate)),('controller.tls_private_key',str(key)),('controller.bind_address','127.0.0.1' if initial else '0.0.0.0'),('controller.database_directory',str(core/'database')),('controller.mods_directory',str(core/'mods')),('controller.allow_plugin_install','false'),('controller.allow_plugin_updates','false'),('controller.allow_remote_updates','false')]:config('controller',key,value)
        for key,value in [('host.name','Tyravex local host'),('host.controller_url',f'https://127.0.0.1:{int(port)+1}/'),('host.factorio_directory',str(distribution/'factorio')),('host.instances_directory',str(core/'instances')),('host.mods_directory',str(base/'mods')),('host.factorio_port_range',port),('host.allow_plugin_install','false'),('host.allow_plugin_updates','false'),('host.allow_remote_updates','false')]:config('host',key,value)
        disable_plaintext()
        if initial:
            call('controller','bootstrap','create-admin','tyravex-internal')
            call('controller','bootstrap','create-ctl-config','tyravex-internal','--output',str(core/'config-ctl.json'))
        else:
            # Refresh only the local CLI address after an administrator allocation change.
            def readdress(old):
                data=json.loads(old);data['ctl.controller_url']=f'https://127.0.0.1:{int(port)+1}/';return json.dumps(data).encode()
            _managed_file(core,[],'config-ctl.json',readdress)
        if not initial:
            _clusterio_saves_projection(base,core);_clusterio_existing_world(base)
        controller=start('controller');wait_controller(controller);host=start('host');host_id=wait_host(host)
        instances=json.loads(ctl('--output','json','instance','list'))
        if initial:
            if instances:raise ValueError('CLUSTERIO_EXISTING_INSTANCES')
            ctl('user','create','service-viewer')
            ctl('role','create','Tyravex Service Viewer',*[argument for permission in _CLUSTERIO_PERMISSIONS for argument in ('--permissions',permission)])
            roles=json.loads(ctl('--output','json','role','list'));role=[r for r in roles if r['name']=='Tyravex Service Viewer'];assert len(role)==1
            ctl('user','set-roles','service-viewer',str(role[0]['id']))
            ctl('instance','create','Managed Factorio','--id','1');ctl('instance','assign','1',str(host_id))
        elif len(instances)!=1 or instances[0]['id']!=1:raise ValueError('CLUSTERIO_INSTANCE_STATE_INVALID')
        settings={'name':values['SERVER_NAME'],'max_players':int(values['MAX_PLAYERS']),'visibility':{'public':values['LAN_ONLY']=='false','lan':False},'require_user_verification':values['LAN_ONLY']=='false','username':values['FACTORIO_USERNAME'],'token':values['FACTORIO_TOKEN'],'game_password':values['SERVER_PASSWORD'],'autosave_interval':5,'auto_pause':False}
        for key,value in [('factorio.version','2.1.28'),('factorio.game_port',str(port)),('instance.auto_start','false'),('instance.restart_after_crash','false'),('factorio.settings',json.dumps(settings))]:ctl('instance','config','set','1',key,value)
        if initial:
            _clusterio_saves_projection(base,core,initial=True)
            ctl('instance','save','create','1','world.zip',timeout=150)
            # Flush native roles before exposing the HTTP endpoint or issuing owner access.
            finish(host);finish(controller)
            call('controller','bootstrap','create-ctl-config','service-viewer','--output',str(core/'viewer.json'))
            owner=private_json(core/'viewer.json');token=owner['ctl.controller_token']
            _managed_file(base,[],'clusterio-access.json',lambda _old:json.dumps({'user':'service-viewer','token':token,'clusterioVersion':'2.1.2'}).encode())
            config('controller','controller.bind_address','0.0.0.0')
            _managed_file(core,[],'installation.json',lambda _old:b'{"schema":1,"phase":"complete"}\n')
            controller=start('controller');wait_controller(controller);host=start('host');wait_host(host)
        _clusterio_existing_world(base)
        ctl('instance','start','1','--save','world.zip',timeout=150);game_started=True
        ctl('instance','send-rcon','1','/silent-command rcon.print(game.tick)')
        print('CLUSTERIO_STANDALONE_READY',flush=True)
        while not stopping:
            if host.poll() is not None or controller.poll() is not None:raise ValueError('CLUSTERIO_NATIVE_PROCESS_EXITED')
            time.sleep(.25)
        current=json.loads(ctl('--output','json','instance','list'))
        if len(current)!=1 or current[0]['id']!=1:raise ValueError('CLUSTERIO_INSTANCE_STATE_INVALID')
        if current[0]['status']=='stopped':
            _clusterio_existing_world(base);print('CLUSTERIO_INSTANCE_ALREADY_STOPPED',flush=True)
        else:
            ctl('instance','stop','1',timeout=100);print('CLUSTERIO_WORLD_SAVED_AND_STOPPED',flush=True)
        game_started=False
        finish(host);finish(controller);success=True
        print('CLUSTERIO_STACK_STOPPED',flush=True)
    except Exception as error:
        code=str(error) if re.fullmatch(r"CLUSTERIO_[A-Z_]+",str(error)) else "CLUSTERIO_NATIVE_EXCEPTION"
        _managed_file(core,[],"failure.json",lambda _old:json.dumps({"operation":operation,"code":code,"type":type(error).__name__}).encode())
        raise
    finally:
        # A failed save/child exit never becomes a successful service stop.
        for _name,child in reversed(children):
            if child.poll() is None:
                try:finish(child)
                except Exception:
                    child.kill();child.wait(timeout=10);success=False
        for stream in logs:stream.close()
        for sig,handler in previous.items():signal.signal(sig,handler)
    return 0 if success and not game_started else 1
