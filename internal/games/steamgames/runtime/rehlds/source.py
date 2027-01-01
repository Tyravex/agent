"""Build a fixed, headless legacy server fixture using anonymous, authorized Steam depots."""
from pathlib import Path,PurePosixPath
import hashlib,json,os,re,shutil,subprocess,urllib.parse,urllib.request,zipfile

SOURCE=Path('/source');OUTPUT=Path('/opt/tyravex/rehlds');BASE=OUTPUT/'base';LEGAL=OUTPUT/'sources'

def download(spec,target):
    # Executable inputs are compiled identities; no URL is accepted from a service or catalog.
    assert urllib.parse.urlsplit(spec['url']).scheme=='https'
    target.parent.mkdir(parents=True,exist_ok=True)
    digest=hashlib.sha256();size=0
    with urllib.request.urlopen(urllib.request.Request(spec['url'],headers={'User-Agent':'Tyravex-ReHLDS-Builder'}),timeout=60) as reply,target.open('xb') as stream:
        while chunk:=reply.read(65536):
            size+=len(chunk);assert size<=spec['bytes'];digest.update(chunk);stream.write(chunk)
    assert size==spec['bytes'] and digest.hexdigest()==spec['sha256']

def safe_path(name):
    path=PurePosixPath(name)
    assert not path.is_absolute() and '..' not in path.parts and '\\' not in name
    assert not any(part.lower() in {'sound','sounds','music','media','cl_dlls'} for part in path.parts)
    assert path.suffix.lower() not in {'.mp3','.wav','.ogg','.flac','.m4a','.opus','.wem','.bank','.mid','.midi'}
    return path

def build():
    identities=json.loads((SOURCE/'identity.json').read_bytes());jobs=json.loads((SOURCE/'depots.json').read_bytes())
    BASE.mkdir(parents=True);LEGAL.mkdir();tool=Path('/build/tool');tool.mkdir(parents=True)
    for spec in identities['sources']:download(spec,LEGAL/spec['filename'])
    tool_spec=identities['tool'];archive=LEGAL/'DepotDownloader-framework.zip';download(tool_spec,archive)
    with zipfile.ZipFile(archive) as z:
        assert len(z.infolist())==12
        for item in z.infolist():
            p=safe_path(item.filename);assert len(p.parts)==1 and item.file_size<16*1024**2
            (tool/p.name).write_bytes(z.read(item))
    config=json.loads((tool/'DepotDownloader.runtimeconfig.json').read_bytes())
    assert config['runtimeOptions']['rollForward']=='LatestMajor'
    environment=dict(os.environ,HOME='/build/home',DOTNET_PROCESSOR_COUNT='2',DOTNET_CLI_TELEMETRY_OPTOUT='1')
    for job in jobs:
        assert job['app']=='90' and job['depot'] in {'4','11','1'} and re.fullmatch(r'[0-9]{19}',job['manifest'])
        listing=Path('/build')/('files-'+job['depot']+'.txt')
        listing.write_text(''.join(str(safe_path(file['path']))+'\n' for file in job['files']))
        subprocess.run(['/opt/dotnet/dotnet',str(tool/'DepotDownloader.dll'),'-app','90','-depot',job['depot'],'-manifest',job['manifest'],'-os','linux','-branch','steam_legacy','-filelist',str(listing),'-max-downloads','2','-dir',str(BASE)],env=environment,check=True,timeout=900)
        for file in job['files']:
            p=BASE/safe_path(file['path']);assert p.is_file() and not p.is_symlink() and p.stat().st_size==file['bytes']
            assert (file['bytes']==0 and file['sha1']=='0'*40) or hashlib.sha1(p.read_bytes()).hexdigest()==file['sha1']
    # Extract only the reviewed Linux overlay. Original source archives and notices remain available.
    for overlay in identities['overlays']:
        archive=LEGAL/overlay['filename'];download(overlay,archive)
        with zipfile.ZipFile(archive) as z:
            for entry in overlay['entries']:
                path=safe_path(entry.removeprefix('bin/linux32/'));item=z.getinfo(entry)
                assert 0<item.file_size<8*1024**2 and not (item.external_attr>>16)&0o170000==0o120000
                target=BASE/path;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(z.read(item))
    cache=BASE/'.DepotDownloader'
    if cache.exists():shutil.rmtree(cache)
    (BASE/'steam_appid.txt').write_text('10\n')
    inventory={}
    for p in BASE.rglob('*'):
        assert not p.is_symlink()
        if p.is_file():
            safe_path(p.relative_to(BASE).as_posix());os.chmod(p,0o755 if p.name=='hlds_linux' else 0o644)
            inventory[p.relative_to(BASE).as_posix()]={'bytes':p.stat().st_size,'sha256':hashlib.sha256(p.read_bytes()).hexdigest()}
    assert len(inventory)>=1100
    (OUTPUT/'files.json').write_text(json.dumps(inventory,sort_keys=True)+'\n')
    (OUTPUT/'identity.json').write_bytes((SOURCE/'identity.json').read_bytes())
    print('REHLDS_PINNED_HEADLESS_BASE_VERIFIED',len(inventory),flush=True)

if __name__=='__main__':build()
