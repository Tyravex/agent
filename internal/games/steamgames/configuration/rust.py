"""Keep Rust control credentials outside the owner's project and public allocations."""
def configure_rust(recipe,base):
    import json,secrets,re
    # A profile change cannot silently run binaries installed from a different branch.
    expected='staging' if recipe.get('selectedProfile')=='staging' else 'public'
    parent=os.open('/app',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        try:fd=os.open('.rust-install-branch',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=parent)
        except FileNotFoundError:
            # Existing stable services predate this marker; staging never gets this fallback.
            if expected!='public':raise ValueError('Rust branch installation required')
        else:
            with os.fdopen(fd,'rb') as stream:
                info=os.fstat(stream.fileno())
                if not stat.S_ISREG(info.st_mode) or info.st_nlink!=1 or info.st_mode&0o077:raise ValueError('invalid Rust installation marker')
                if stream.read(32)!=(expected+'\n').encode():raise ValueError('Rust branch installation required')
    finally:os.close(parent)
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024<=primary<=65534:raise ValueError('invalid allocation')
    # Control listens only in this container's loopback namespace; it is never published.
    parent=os.open('/app',os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    try:
        try:
            fd=os.open('.rust-control.json',os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=parent)
        except FileNotFoundError:
            secret=secrets.token_hex(32)
            fd=os.open('.rust-control.json',os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=parent)
            with os.fdopen(fd,'wb') as stream:
                stream.write(json.dumps({'password':secret}).encode());stream.flush();os.fsync(stream.fileno())
        else:
            with os.fdopen(fd,'rb') as stream:
                if not stat.S_ISREG(os.fstat(stream.fileno()).st_mode):raise ValueError('invalid control file')
                secret=json.loads(stream.read(1025))['password']
            if not isinstance(secret,str) or not re.fullmatch('[a-f0-9]{64}',secret):raise ValueError('invalid control credential')
    finally:os.close(parent)
    def transform(raw):
        original=raw.decode('utf-8-sig').splitlines()
        protected={'server.port','server.queryport','rcon.ip','rcon.port','rcon.password','rcon.web','app.port'}
        lines=[line for line in original if not re.split(r'[\s=]+',line.lstrip().lower(),maxsplit=1)[0] in protected]
        # Persist only managed ports here; the private startup credential stays outside the editable project.
        lines.extend(['server.port '+str(primary),'server.queryport '+str(primary+1)])
        return ('\n'.join(lines)+'\n').encode()
    _managed_file(base,['server','tyravex','cfg'],'server.cfg',transform)
    global _rust_control_password
    _rust_control_password=secret

def launch_rust(binary,arguments):
    import subprocess,signal,sys
    # Current Rust reads its RCON password from process argv, not server.cfg.
    # Expand it only inside the container, then filter the child's complete output stream.
    private=['+rcon.ip','127.0.0.1','+rcon.port','28017','+rcon.web','1','+rcon.password',_rust_control_password,'+app.port','1-']
    def oom_kills():
        return int(dict(line.split() for line in pathlib.Path('/sys/fs/cgroup/memory.events').read_text().splitlines())['oom_kill'])
    import pathlib
    initial_oom=oom_kills()
    child=subprocess.Popen([str(binary)]+arguments+private,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
    def relay(number,frame):
        if child.poll() is None:child.send_signal(number)
    signal.signal(signal.SIGTERM,relay);signal.signal(signal.SIGINT,relay)
    secret=_rust_control_password.encode();pending=b''
    while True:
        block=os.read(child.stdout.fileno(),65536)
        if not block:break
        pending=(pending+block).replace(secret,b'[REDACTED]')
        if len(pending)>len(secret):
            sys.stdout.buffer.write(pending[:-len(secret)]);sys.stdout.buffer.flush();pending=pending[-len(secret):]
    sys.stdout.buffer.write(pending.replace(secret,b'[REDACTED]'));sys.stdout.buffer.flush()
    code=child.wait();exit_code=code if code>=0 else 128-code
    print('TYRAVEX_RUST_EXIT code='+str(exit_code)+' oomKillDelta='+str(oom_kills()-initial_oom),flush=True)
    raise SystemExit(exit_code)
