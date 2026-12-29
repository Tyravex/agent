"""Keep Citadel transport allocations authoritative and replace the unsafe factory admin password."""
import contextlib, io, re, secrets

def _citadel_ini(base, filename, mutate):
    # Walk with directory descriptors so a service-controlled symlink cannot redirect a write.
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    temporary=None
    try:
        for component in ['Citadel','Saved','Config','LinuxServer']:
            try:os.mkdir(component,mode=0o700,dir_fd=directory)
            except FileExistsError:pass
            child=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=directory)
            os.close(directory);directory=child
        parser=configparser.ConfigParser(interpolation=None,strict=True,default_section="default")
        try:descriptor=os.open(filename,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=directory)
        except FileNotFoundError:descriptor=None
        if descriptor is not None:
            with os.fdopen(descriptor,'rb') as stream:
                metadata=os.fstat(stream.fileno())
                if not stat.S_ISREG(metadata.st_mode) or metadata.st_size>131072:raise ValueError('invalid configuration')
                raw=stream.read(131073)
            if len(raw)>131072:raise ValueError('invalid configuration')
            text=raw.decode('utf-8-sig')
            text=re.sub(r'^\s*\[([^\]\r\n]+)\]\s*$',lambda match:'['+match.group(1).lower()+']',text,flags=re.M)
            parser.read_string(text)
            if parser.defaults():raise ValueError('ambiguous defaults')
        mutate(parser)
        output=io.StringIO();parser.write(output);data=output.getvalue().encode('utf-8')
        if len(data)>131072:raise ValueError('invalid configuration')
        temporary='.tyravex-'+secrets.token_hex(12)
        descriptor=os.open(temporary,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW,0o600,dir_fd=directory)
        with os.fdopen(descriptor,'wb') as stream:
            stream.write(data);stream.flush();os.fsync(stream.fileno())
        os.rename(temporary,filename,src_dir_fd=directory,dst_dir_fd=directory);temporary=None
        os.fsync(directory)
    finally:
        if temporary is not None:
            with contextlib.suppress(FileNotFoundError):os.unlink(temporary,dir_fd=directory)
        os.close(directory)

def configure_citadel(recipe,base):
    primary=int(os.environ['TYRAVEX_GAME_HOST_PORT'])
    if not 1024<=primary<=65534:raise ValueError('invalid allocation')
    def section(parser,name):
        if not parser.has_section(name):parser.add_section(name)
        return parser[name]
    def game(parser):
        transport=section(parser,'uworks');transport['connectionport']=str(primary);transport['queryport']=str(primary+1)
        admin=section(parser,'/script/citadel.socialmanager')
        # Never publish a server with the vendor's publicly known administrator password.
        if admin.get('password','').strip().strip('"').lower() in ['', 'citadel123','youradminpassword']:
            admin['password']=secrets.token_hex(24)
    def engine(parser):section(parser,'url')['port']=str(primary)
    _citadel_ini(base,'Game.ini',game)
    _citadel_ini(base,'Engine.ini',engine)
