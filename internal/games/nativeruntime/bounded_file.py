"""Bounded atomic file transforms anchored to a non-following directory descriptor."""
import contextlib, io, os, secrets, stat

def _managed_file(base,components,filename,transform):
    directory=os.open(base,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW)
    temporary=None
    try:
        for component in components:
            try:os.mkdir(component,mode=0o700,dir_fd=directory)
            except FileExistsError:pass
            child=os.open(component,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW,dir_fd=directory)
            os.close(directory);directory=child
        try:descriptor=os.open(filename,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK,dir_fd=directory)
        except FileNotFoundError:descriptor=None
        raw=b''
        if descriptor is not None:
            with os.fdopen(descriptor,'rb') as stream:
                metadata=os.fstat(stream.fileno())
                if not stat.S_ISREG(metadata.st_mode) or metadata.st_size>131072:raise ValueError('invalid configuration')
                raw=stream.read(131073)
            if len(raw)>131072:raise ValueError('invalid configuration')
        data=transform(raw)
        if not isinstance(data,bytes) or len(data)>131072:raise ValueError('invalid configuration')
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
