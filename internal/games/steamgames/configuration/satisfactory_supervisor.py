"""Claim on loopback before exposure; save and shut down through the authenticated native API."""
import contextlib
import signal
import subprocess
import threading
import time


def launch_satisfactory(binary, arguments, base):
    settings = satisfactory_settings(os.environ)
    port = int(settings['TYRAVEX_GAME_HOST_PORT'])
    certificate = satisfactory_certificate(base)
    state = satisfactory_state(base)
    if state and state.get('stage') != 'ready':
        # A previous interrupted creation requires reconciliation, never another world creation.
        raise SatisfactoryAPIError('initialization_recovery_required')
    api = SatisfactoryAPI(port, certificate, state.get('token',''))
    requested = threading.Event()
    sensitive = {settings['ADMIN_PASSWORD'], settings['JOIN_PASSWORD']}
    if api.token:
        sensitive.add(api.token)
    previous = {number:signal.signal(number, lambda _n,_f:requested.set()) for number in (signal.SIGINT,signal.SIGTERM)}
    token_pattern = re.compile(rb'[A-Za-z0-9+/=_-]{8,}\.[a-fA-F0-9]{16,256}')

    def spawn(private):
        _managed_unreal_ini(base, ['FactoryGame','Saved','Config','LinuxServer'], 'Engine.ini',
                           lambda _old:{'HTTPServer.Listeners':{'DefaultBindAddress':'127.0.0.1' if private else '0.0.0.0'}})
        child = subprocess.Popen([str(binary), *arguments, '-multihome=' + ('127.0.0.1' if private else '0.0.0.0')],
                                 stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        def relay():
            while True:
                line = child.stdout.readline(32769)
                if not line:
                    return
                if len(line) > 32768:
                    # Do not let a split credential span independently printed chunks.
                    while line and not line.endswith(b'\n'):
                        line = child.stdout.readline(32769)
                    os.write(sys.stdout.fileno(), b'[native log line omitted: size limit]\n')
                    continue
                line = token_pattern.sub(b'[redacted]', line)
                for value in tuple(sensitive):
                    if value:
                        line = line.replace(value.encode(), b'[redacted]')
                os.write(sys.stdout.fileno(), line)
        reader = threading.Thread(target=relay, name='satisfactory-output', daemon=True)
        reader.start()
        return child, reader

    def private_bindings():
        checked = False
        for protocol, expected in (('tcp',{port,port+1}), ('udp',{port})):
            for suffix in ('','6'):
                for row in pathlib.Path('/proc/net/'+protocol+suffix).read_text().splitlines()[1:]:
                    address = row.split()[1]
                    host, number = address.split(':')
                    if int(number,16) not in expected or protocol=='tcp' and row.split()[3]!='0A':
                        continue
                    if host not in ('0100007F','00000000000000000000000001000000'):
                        raise SatisfactoryAPIError('private_binding_not_confirmed')
                    if protocol=='tcp' and int(number,16)==port:
                        checked = True
        if not checked:
            raise SatisfactoryAPIError('private_binding_not_confirmed')

    def await_api(child, require_world=False):
        deadline = time.monotonic() + 240
        while child.poll() is None and time.monotonic() < deadline:
            try:
                health = api.call('HealthCheck', {'clientCustomData':''})
                if health.get('health') not in ('healthy','slow'):
                    raise SatisfactoryAPIError('not_ready')
                if not require_world:
                    return {}
                game = api.call('QueryServerState').get('serverGameState', {})
                if game.get('isGameRunning'):
                    return game
            except (OSError, ValueError, SatisfactoryAPIError):
                pass
            time.sleep(.5)
        raise SatisfactoryAPIError('startup_timeout')

    def generate_token(admin):
        result = api.call('RunCommand', {'command':'server.GenerateAPIToken'}, admin)
        matches = token_pattern.findall(result.get('commandResult','').encode())
        if len(matches) != 1:
            raise SatisfactoryAPIError('token_not_issued')
        api.token = matches[0].decode('ascii');sensitive.add(api.token)
        api.call('QueryServerState')

    def shutdown(child, reader, save=True):
        if child.poll() is not None:
            return child.returncode
        game = api.call('QueryServerState').get('serverGameState', {})
        if save and game.get('isGameRunning'):
            api.call('SaveGame', {'saveName':'TyravexPanelStop'})
        api.call('Shutdown')
        code = child.wait(timeout=90)
        reader.join(timeout=2)
        child.stdout.close()
        if code != 0:
            raise SatisfactoryAPIError('shutdown_failed')
        return code

    child = reader = None
    try:
        if not state:
            # Published container ports cannot reach the first unclaimed, loopback-only process.
            child, reader = spawn(True)
            await_api(child)
            private_bindings()
            initial = api.call('PasswordlessLogin', {'minimumPrivilegeLevel':'InitialAdmin'}, '')['authenticationToken']
            admin = api.call('ClaimServer', {'serverName':settings['SERVER_NAME'], 'adminPassword':settings['ADMIN_PASSWORD']}, initial)['authenticationToken']
            sensitive.add(admin)
            generate_token(admin)
            api.call('SetClientPassword', {'password':settings['JOIN_PASSWORD']})
            state = {'schemaVersion':1, 'token':api.token, 'name':settings['SERVER_NAME'],
                     'adminDigest':hashlib.sha256(settings['ADMIN_PASSWORD'].encode()).hexdigest(),
                     'joinDigest':hashlib.sha256(settings['JOIN_PASSWORD'].encode()).hexdigest(), 'world':settings['WORLD_NAME'], 'stage':'creating'}
            satisfactory_state(base, state)
            try:
                api.call('CreateNewGame', {'newGameData':{'sessionName':settings['WORLD_NAME'], 'mapName':'',
                         'startingLocation':settings['STARTING_LOCATION'], 'bSkipOnboarding':True,
                         'gameModeSettings':{}, 'advancedGameSettings':{}, 'customOptionsOnlyForModding':{}}})
            except TimeoutError:
                # Never repeat a possibly accepted world creation after a transport timeout.
                pass
            game = await_api(child, True)
            if game.get('activeSessionName') != settings['WORLD_NAME']:
                raise SatisfactoryAPIError('world_not_confirmed')
            private_bindings()
            api.call('SetAutoLoadSessionName', {'sessionName':settings['WORLD_NAME']})
            shutdown(child, reader)
            state['stage']='ready';satisfactory_state(base,state)
            child = reader = None
            if requested.is_set():
                return 0
        child, reader = spawn(False)
        await_api(child, True)
        # An owner may revoke integration tokens. Fail closed instead of changing authentication.
        game = api.call('QueryServerState').get('serverGameState', {})
        admin_digest = hashlib.sha256(settings['ADMIN_PASSWORD'].encode()).hexdigest()
        if state.get('adminDigest') != admin_digest:
            api.call('SetAdminPassword', {'password':settings['ADMIN_PASSWORD']})
            # Native password rotation invalidates player/admin sessions, not application tokens.
            # Its returned player token is not an administrator token for this headless caller.
            api.call('QueryServerState')
            state['adminDigest'] = admin_digest
        join_digest = hashlib.sha256(settings['JOIN_PASSWORD'].encode()).hexdigest()
        if state.get('joinDigest') != join_digest:
            api.call('SetClientPassword', {'password':settings['JOIN_PASSWORD']});state['joinDigest'] = join_digest
        if state.get('name') != settings['SERVER_NAME']:
            api.call('RenameServer', {'serverName':settings['SERVER_NAME']});state['name'] = settings['SERVER_NAME']
        satisfactory_state(base, state)
        print('TYRAVEX_SATISFACTORY_READY', flush=True)
        while child.poll() is None:
            if requested.wait(.2):
                return shutdown(child, reader)
        code = child.wait();reader.join(timeout=2);child.stdout.close()
        return code if code >= 0 else 128-code
    except Exception:
        # Keep all native API payloads and private state out of the service console.
        print('SATISFACTORY_CONTROL_FAILED', file=sys.stderr, flush=True)
        if child is not None and child.poll() is None:
            with contextlib.suppress(Exception):
                child.send_signal(signal.SIGINT)
                child.wait(timeout=90)
            # Never exit PID 1 with a live child and silently kill a potentially unsaved world.
            while child.poll() is None:
                time.sleep(.5)
        return 1
    finally:
        for number, handler in previous.items():
            signal.signal(number, handler)
