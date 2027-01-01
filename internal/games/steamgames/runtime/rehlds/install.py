"""Install the compiled ReHLDS profile; never silently convert an existing Vanilla service."""
from pathlib import Path
import hashlib,json,os,re,shutil,stat,tempfile,uuid

ROOT=Path('/app');PROJECT=ROOT/'project';RUNTIME=Path('/opt/tyravex/rehlds');RECEIPT=ROOT/'.tyravex-rehlds-install.json';SDK=Path('/opt/steamcmd/linux32')

def regular(path):
    metadata=path.lstat()
    if not stat.S_ISREG(metadata.st_mode):raise ValueError('REHLDS_INSTALLATION_INVALID')
    return metadata

def install():
    if ROOT.is_symlink() or PROJECT.is_symlink() or (PROJECT.exists() and not PROJECT.is_dir()):raise ValueError('REHLDS_INSTALLATION_INVALID')
    disk=int(os.environ['TYRAVEX_DISK_MB']);assert 512<=disk<=16*1024*1024
    identity=hashlib.sha256((RUNTIME/'identity.json').read_bytes()).hexdigest()
    files=json.loads((RUNTIME/'files.json').read_bytes())
    prior=None
    if RECEIPT.exists() or RECEIPT.is_symlink():
        assert regular(RECEIPT).st_size<16384;prior=json.loads(RECEIPT.read_bytes())
        assert prior.get('profile')=='rehlds' and prior.get('schema')==1
    PROJECT.mkdir(exist_ok=True)
    if any(PROJECT.iterdir()) and prior is None:raise ValueError('REHLDS_FRESH_INSTALL_REQUIRED')
    stage=Path(tempfile.mkdtemp(prefix='.rehlds-install-',dir=ROOT));backup=ROOT/('.rehlds-previous-'+uuid.uuid4().hex);committed=False
    try:
        # Preserve owner configuration/maps/addons on a reinstall of this already identified profile.
        used=0;count=0
        for p in PROJECT.rglob('*'):
            m=p.lstat();assert stat.S_ISREG(m.st_mode) or stat.S_ISDIR(m.st_mode)
            if p.is_file():used+=m.st_size;count+=1
        required=sum(item['bytes'] for item in files.values())
        if count>50000 or used+required>disk*1024**2 or shutil.disk_usage(ROOT).free<used+required+64*1024**2:raise ValueError('REHLDS_DISK_LIMIT')
        shutil.copytree(PROJECT,stage,dirs_exist_ok=True)
        for name,expected in files.items():
            source=RUNTIME/'base'/name;assert regular(source).st_size==expected['bytes']
            assert hashlib.sha256(source.read_bytes()).hexdigest()==expected['sha256']
            target=stage/name
            if target.exists() and target.suffix.lower()=='.cfg':continue
            target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(source,target);os.chmod(target,0o750 if name=='hlds_linux' else 0o640)
        config=stage/'cstrike/server.cfg'
        if prior is None:
            original=config.read_bytes() if config.exists() else b''
            config.write_bytes(original+b'\n// Tyravex initial server defaults; subsequent owner edits are retained.\nhostname "Tyravex ReHLDS"\nsv_lan 0\nrcon_password ""\nsv_allowdownload 0\nsv_allowupload 0\nsv_downloadurl ""\n')
        # A nonempty per-service identity and complete SDK directory are independent of project files.
        home=ROOT/'.steam-home';sdk=home/'.steam/sdk32'
        for p in [home,home/'.steam',sdk]:
            if p.is_symlink() or (p.exists() and not p.is_dir()):raise ValueError('REHLDS_INSTALLATION_INVALID')
        sdk.mkdir(parents=True,exist_ok=True)
        for source in SDK.iterdir():
            if not source.is_symlink() and source.is_file():
                target=sdk/source.name
                if target.is_symlink() or (target.exists() and not target.is_file()):raise ValueError('REHLDS_INSTALLATION_INVALID')
                shutil.copyfile(source,target)
        # No shell, external mod installer, Reunion, or alternative authentication module is installed.
        PROJECT.rename(backup);stage.rename(PROJECT)
        receipt={'schema':1,'profile':'rehlds','identitySha256':identity,'rehlds':'3.15.0.896','regamedll':'5.30.0.814','map':'de_dust2'}
        temp=ROOT/('.rehlds-receipt-'+uuid.uuid4().hex)
        with temp.open('x') as stream:stream.write(json.dumps(receipt)+'\n');stream.flush();os.fsync(stream.fileno())
        os.chmod(temp,0o600);os.replace(temp,RECEIPT);committed=True
        shutil.rmtree(backup)
    finally:
        # A failed receipt commit restores the original project; successful installation keeps owner data.
        if backup.exists() and not committed:
            if PROJECT.exists():PROJECT.rename(stage)
            backup.rename(PROJECT)
        if stage.exists():shutil.rmtree(stage)
    print('REHLDS_INSTALLATION_VERIFIED',flush=True)

if __name__=='__main__':
    try:install()
    except Exception as error:
        code=str(error)
        raise SystemExit(code if code in {'REHLDS_FRESH_INSTALL_REQUIRED','REHLDS_DISK_LIMIT'} else 'REHLDS_INSTALLATION_INVALID') from None
