"""Publish the compiled server fixture atomically, retaining owner data on identified reinstalls."""
from pathlib import Path
import hashlib,json,os,shutil,stat,tempfile,uuid

ROOT=Path('/app');PROJECT=ROOT/'project';RUNTIME=Path('/opt/tyravex/svencoop');RECEIPT=ROOT/'.tyravex-svencoop-install.json'

def regular(path):
    metadata=path.lstat()
    if not stat.S_ISREG(metadata.st_mode):raise ValueError('SVENCOOP_INSTALLATION_INVALID')
    return metadata

def install():
    if ROOT.is_symlink() or PROJECT.is_symlink() or (PROJECT.exists() and not PROJECT.is_dir()):raise ValueError('SVENCOOP_INSTALLATION_INVALID')
    disk=int(os.environ['TYRAVEX_DISK_MB']);assert 4096<=disk<=16*1024*1024
    identity=hashlib.sha256((RUNTIME/'identity.json').read_bytes()).hexdigest()
    files=json.loads((RUNTIME/'files.json').read_bytes());prior=None
    if RECEIPT.exists() or RECEIPT.is_symlink():
        assert regular(RECEIPT).st_size<16384;prior=json.loads(RECEIPT.read_bytes())
        assert prior.get('game')=='svencoop' and prior.get('schema')==1 and prior.get('identitySha256')==identity
    PROJECT.mkdir(exist_ok=True)
    if any(PROJECT.iterdir()) and prior is None:raise ValueError('SVENCOOP_FRESH_INSTALL_REQUIRED')
    stage=Path(tempfile.mkdtemp(prefix='.svencoop-install-',dir=ROOT));backup=ROOT/('.svencoop-previous-'+uuid.uuid4().hex);committed=False
    try:
        used=0;count=0
        for p in PROJECT.rglob('*'):
            m=p.lstat()
            if stat.S_ISLNK(m.st_mode):
                assert p.relative_to(PROJECT).as_posix()=='libSDL2.so' and os.readlink(p)=='libSDL2-2.0.so.0'
            else:
                assert stat.S_ISREG(m.st_mode) or stat.S_ISDIR(m.st_mode)
                if stat.S_ISREG(m.st_mode):used+=m.st_size;count+=1
        required=sum(f.get('bytes',0) for f in files.values())
        if count>50000 or used+required>disk*1024**2 or shutil.disk_usage(ROOT).free<used+required+64*1024**2:raise ValueError('SVENCOOP_DISK_LIMIT')
        shutil.copytree(PROJECT,stage,dirs_exist_ok=True,symlinks=True)
        for name,expected in files.items():
            source=RUNTIME/'base'/name;target=stage/name
            if 'link' in expected:
                assert name=='libSDL2.so' and expected['link']=='libSDL2-2.0.so.0' and source.is_symlink() and os.readlink(source)==expected['link']
                if target.exists() or target.is_symlink():target.unlink()
                target.symlink_to(expected['link']);continue
            assert regular(source).st_size==expected['bytes']
            with source.open('rb') as stream:assert hashlib.file_digest(stream,'sha256').hexdigest()==expected['sha256']
            if target.exists() and target.suffix.lower()=='.cfg':continue
            target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source,target);os.chmod(target,0o750 if name=='svends_i686' else 0o640)
        if prior is None:
            config=stage/'svencoop/server.cfg'
            config.write_bytes(config.read_bytes()+b'\n// Tyravex initial defaults; owner configuration is retained on subsequent installs.\nhostname "Tyravex Sven Co-op"\nsv_allowdownload 0\nsv_allowupload 0\nsv_downloadurl ""\nrcon_password ""\n')
        home=ROOT/'.steam-home'
        if home.is_symlink() or (home.exists() and not home.is_dir()):raise ValueError('SVENCOOP_INSTALLATION_INVALID')
        home.mkdir(exist_ok=True)
        PROJECT.rename(backup);stage.rename(PROJECT)
        receipt={'schema':1,'game':'svencoop','identitySha256':identity,'buildId':'16648738','gameVersion':'5.26','allAudioExcluded':True}
        temp=ROOT/('.svencoop-receipt-'+uuid.uuid4().hex)
        with temp.open('x') as stream:stream.write(json.dumps(receipt)+'\n');stream.flush();os.fsync(stream.fileno())
        os.chmod(temp,0o600);os.replace(temp,RECEIPT);committed=True;shutil.rmtree(backup)
    finally:
        # A failed receipt commit restores the original project instead of leaving a partial installation.
        if backup.exists() and not committed:
            if PROJECT.exists():PROJECT.rename(stage)
            backup.rename(PROJECT)
        if stage.exists():shutil.rmtree(stage)
    print('SVENCOOP_INSTALLATION_VERIFIED',flush=True)

if __name__=='__main__':
    try:install()
    except Exception as error:
        code=str(error)
        raise SystemExit(code if code in {'SVENCOOP_FRESH_INSTALL_REQUIRED','SVENCOOP_DISK_LIMIT'} else 'SVENCOOP_INSTALLATION_INVALID') from None
