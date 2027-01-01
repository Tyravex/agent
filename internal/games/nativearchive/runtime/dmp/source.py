"""Build only pinned DMP server sources with retained notices and bounded compatibility patches."""
import hashlib
import json
import os
import shutil
import stat
import zipfile
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

def trusted(url):
    p=urlsplit(url)
    if p.scheme!='https' or p.hostname not in {'github.com','codeload.github.com'} or p.username or p.password or p.port not in (None,443) or p.fragment:
        raise ValueError('DMP_SOURCE_HOST_INVALID')
    return url

class Redirect(HTTPRedirectHandler):
    max_redirections=3
    def redirect_request(self,req,fp,code,msg,headers,newurl):
        return super().redirect_request(req,fp,code,msg,headers,trusted(newurl))

def prepare(root=Path('/opt/dmp-build'),inputs=Path('/source')):
    identity=json.loads((inputs/'identity.json').read_bytes())
    root.mkdir();source=root/'src';source.mkdir()
    for item in identity['sources']:
        repo=item['repository'].split('/')[-1];sha=item['commit']
        if not __import__('re').fullmatch(r'[a-zA-Z0-9]+',repo) or not __import__('re').fullmatch(r'[a-f0-9]{40}',sha):raise ValueError('DMP_SOURCE_IDENTITY_INVALID')
        archive=root/(repo+'-'+sha+'.zip');digest=hashlib.sha256();count=0
        url='https://codeload.github.com/'+item['repository']+'/zip/'+sha
        with build_opener(Redirect()).open(Request(trusted(url),headers={'User-Agent':'Tyravex-native-headless-review'}),timeout=45) as response,archive.open('xb') as output:
            trusted(response.url)
            if response.status!=200:raise ValueError('DMP_SOURCE_DOWNLOAD_FAILED')
            while chunk:=response.read(65536):
                count+=len(chunk)
                if count>item['bytes']:raise ValueError('DMP_SOURCE_SIZE_INVALID')
                digest.update(chunk);output.write(chunk)
        if count!=item['bytes'] or digest.hexdigest()!=item['sha256']:raise ValueError('DMP_SOURCE_INTEGRITY_FAILED')
        destination=source if repo=='DarkMultiPlayer' else source/'External'/repo
        destination.mkdir(exist_ok=True,parents=True)
        with zipfile.ZipFile(archive) as package:
            members=package.infolist()
            if len(members)>2000 or sum(m.file_size for m in members)>50*1024**2:raise ValueError('DMP_SOURCE_LIMIT')
            seen=set()
            for entry in members:
                p=PurePosixPath(entry.filename)
                if p in seen or p.is_absolute() or '..' in p.parts or '\\' in entry.filename or ':' in entry.filename or any(ord(c)<32 for c in entry.filename) or p.parts[0]!=repo+'-'+sha or stat.S_ISLNK(entry.external_attr>>16) or p.suffix.lower() in {'.mp3','.ogg','.wav','.bmu','.wem','.bank','.flac','.opus','.mp4','.mid','.midi'}:raise ValueError('DMP_SOURCE_ENTRY_INVALID')
                seen.add(p)
                if len(p.parts)==1:continue
                target=destination.joinpath(*p.parts[1:])
                if entry.is_dir():target.mkdir(parents=True,exist_ok=True)
                else:
                    target.parent.mkdir(parents=True,exist_ok=True)
                    with package.open(entry) as inp,target.open('xb') as out:shutil.copyfileobj(inp,out,65536)
                    os.chmod(target,0o644)
    for relative in identity['projects']:
        p=source/relative;s=p.read_text(encoding='utf-8-sig');old='<TargetFrameworks>net472;net6.0</TargetFrameworks>'
        if s.count(old)!=1 or '<PackageReference' in s:raise ValueError('DMP_PROJECT_IDENTITY_INVALID')
        p.write_text(s.replace(old,'<TargetFramework>net10.0</TargetFramework>'),encoding='utf-8')
    patches=json.loads((inputs/'patches.json').read_bytes())
    for change in patches:
        p=source/change['path'];s=p.read_text(encoding='utf-8-sig')
        if s.count(change['before'])!=1:raise ValueError('DMP_PATCH_IDENTITY_INVALID')
        p.write_text(s.replace(change['before'],change['after']),encoding='utf-8')
    # No NuGet package, game client, remote updater, mod catalog or KSP assembly is required.
    (source/'empty-feed').mkdir()
    tests=source/'TyravexBoundaryProbe';tests.mkdir()
    shutil.copyfile(inputs/'boundary.csproj',tests/'TyravexBoundaryProbe.csproj')
    shutil.copyfile(inputs/'boundary.cs',tests/'Program.cs')
    (root/'identity.json').write_text(json.dumps(identity,sort_keys=True)+'\n',encoding='utf-8')
    shutil.copyfile(inputs/'patches.json',root/'patches.json')

if __name__=='__main__':prepare()
