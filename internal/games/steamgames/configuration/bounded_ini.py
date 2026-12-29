"""Bounded, atomic INI access through non-following directory descriptors."""
import contextlib, io, re, secrets

def _managed_ini(base, components, filename, mutate):
    # Walk with directory descriptors so a service-controlled symlink cannot redirect a write.
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    temporary=None
    try:
        for component in components:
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
            parser.read_string(text)
            # Unreal section names use FString keys: preserve their exact spelling.
            # Reject differently cased duplicates instead of merging conflicting values.
            if len({name.casefold() for name in parser.sections()})!=len(parser.sections()):raise ValueError('ambiguous sections')
            if parser.defaults() or any(name.casefold()=='default' for name in parser.sections()):raise ValueError('ambiguous defaults')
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


def _unreal_section(parser,name):
    # Canonicalize only managed sections; keep owner-defined section names untouched.
    existing=next((section for section in parser.sections() if section.casefold()==name.casefold()),None)
    if existing is not None and existing!=name:
        values=dict(parser[existing]);parser.remove_section(existing);parser.add_section(name)
        parser[name].update(values)
    elif existing is None:parser.add_section(name)
    return parser[name]
