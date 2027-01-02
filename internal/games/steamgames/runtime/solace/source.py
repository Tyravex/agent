"""Build a pinned server-only fixture; no full Steam download, audio, or external mod scripts."""
from pathlib import Path,PurePosixPath
import hashlib,json,os,re,shutil,subprocess,urllib.parse,urllib.request,zipfile

SOURCE=Path('/source');OUTPUT=Path('/opt/tyravex/solace');BASE=OUTPUT/'base';LEGAL=OUTPUT/'sources'
AUDIO={'.mp3','.wav','.ogg','.flac','.m4a','.opus','.wem','.bank','.mid','.midi','.aiff','.aif','.mod','.xm','.it','.s3m'}

def safe_path(name):
    path=PurePosixPath(name)
    assert str(path)==name and not path.is_absolute() and '..' not in path.parts and '\\' not in name
    assert not any(part.lower() in {'sound','sounds','music','media'} for part in path.parts)
    assert 'music' not in name.lower() and path.suffix.lower() not in AUDIO
    assert path.suffix not in {'.resource','.resS'}
    assert not any(part in {'StreamingAssets'} for part in path.parts) or name=='Solace Crafting_Data/StreamingAssets/UnityServicesProjectConfiguration.json'
    return path

def download(spec,target):
    assert urllib.parse.urlsplit(spec['url']).scheme=='https'
    target.parent.mkdir(parents=True,exist_ok=True);digest=hashlib.sha256();size=0
    with urllib.request.urlopen(urllib.request.Request(spec['url'],headers={'User-Agent':'Tyravex-SvenCoop-Builder'}),timeout=60) as reply,target.open('xb') as stream:
        while chunk:=reply.read(65536):
            size+=len(chunk);assert size<=spec['bytes'];digest.update(chunk);stream.write(chunk)
    assert size==spec['bytes'] and digest.hexdigest()==spec['sha256']

def build():
    identity=json.loads((SOURCE/'identity.json').read_bytes());jobs=json.loads((SOURCE/'depots.json').read_bytes())
    assert identity['appId']==1086950 and identity['buildId']=='27525334' and identity['fileCount']==1124 and identity['allAudioExcluded']
    BASE.mkdir(parents=True);LEGAL.mkdir();tool=Path('/build/tool');tool.mkdir(parents=True)
    for spec in identity['sources']:download(spec,LEGAL/spec['filename'])
    archive=LEGAL/'DepotDownloader-framework.zip';download(identity['tool'],archive)
    with zipfile.ZipFile(archive) as z:
        assert len(z.infolist())==12
        for item in z.infolist():
            p=safe_path(item.filename);assert len(p.parts)==1 and item.file_size<16*1024**2
            (tool/p.name).write_bytes(z.read(item))
    environment=dict(os.environ,HOME='/build/home',DOTNET_PROCESSOR_COUNT='2',DOTNET_CLI_TELEMETRY_OPTOUT='1')
    assert len(jobs)==1
    for job in jobs:
        assert job['app']=='1086950' and (job['depot'],job['manifest'])==('1086952','4753144436407038694') and len(job['files'])==1124
        listing=Path('/build')/('files-'+job['depot']+'.txt')
        listing.write_text(''.join(str(safe_path(f['path']))+'\n' for f in job['files']))
        subprocess.run(['/opt/dotnet/dotnet',str(tool/'DepotDownloader.dll'),'-app',job['app'],'-depot',job['depot'],'-manifest',job['manifest'],'-os','linux','-filelist',str(listing),'-max-downloads','2','-dir',str(BASE)],env=environment,check=True,timeout=1200)
        for f in job['files']:
            p=BASE/safe_path(f['path'])
            if p.is_symlink():
                assert f['path']=='libSDL2.so' and os.readlink(p)=='libSDL2-2.0.so.0'
                value=os.readlink(p).encode();assert len(value)==f['bytes'] and hashlib.sha1(value).hexdigest()==f['sha1']
            else:
                assert p.is_file() and p.stat().st_size==f['bytes']
                with p.open('rb') as stream:assert hashlib.file_digest(stream,'sha1').hexdigest()==f['sha1']
    cache=BASE/'.DepotDownloader'
    if cache.exists():shutil.rmtree(cache)
    inventory={}
    for p in BASE.rglob('*'):
        if p.is_dir() and not p.is_symlink():continue
        name=p.relative_to(BASE).as_posix();safe_path(name)
        assert not p.is_symlink()
        if p.is_file():
            os.chmod(p,0o755 if name=='Solace Crafting.x86_64' else 0o644)
            with p.open('rb') as stream:digest=hashlib.file_digest(stream,'sha256').hexdigest()
            inventory[name]={'bytes':p.stat().st_size,'sha256':digest}
    assert len(inventory)==1124 and sum(row['bytes'] for row in inventory.values())==identity['unpackedBytes']
    (OUTPUT/'files.json').write_text(json.dumps(inventory,sort_keys=True)+'\n')
    (OUTPUT/'identity.json').write_bytes((SOURCE/'identity.json').read_bytes())
    assert not list(BASE.rglob('*.resource')) and not list(BASE.rglob('*.resS'))
    print('SOLACE_PINNED_NON_AUDIO_BASE_VERIFIED',len(inventory),flush=True)

if __name__=='__main__':build()
