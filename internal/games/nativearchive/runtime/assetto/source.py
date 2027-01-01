"""Prepare one pinned GPL server source archive, exact dependency patch and resolved package locks."""
import hashlib
import json
import os
from pathlib import Path,PurePosixPath
import shutil
import stat
import zipfile
from urllib.request import HTTPRedirectHandler,Request,build_opener
from urllib.parse import urlsplit

def trusted(url):
    value=urlsplit(url)
    if value.scheme!='https' or value.hostname not in {'github.com','codeload.github.com'} or value.username or value.password or value.port not in (None,443) or value.fragment:raise ValueError('ASSETTO_SOURCE_HOST_INVALID')
    return url

class Redirect(HTTPRedirectHandler):
    max_redirections=3
    def redirect_request(self,req,fp,code,msg,headers,newurl):return super().redirect_request(req,fp,code,msg,headers,trusted(newurl))

def prepare(root=Path('/opt/assetto-build'),inputs=Path('/source')):
    identity=json.loads((inputs/'identity.json').read_bytes());root.mkdir();source=root/'src';source.mkdir()
    archive=root/'AssettoServer-source.zip';digest=hashlib.sha256();length=0
    with build_opener(Redirect()).open(Request(trusted(identity['sourceUrl']),headers={'User-Agent':'Tyravex-headless-source-build'}),timeout=45) as response,archive.open('xb') as output:
        trusted(response.url)
        if response.status!=200:raise ValueError('ASSETTO_SOURCE_DOWNLOAD_FAILED')
        while chunk:=response.read(65536):
            length+=len(chunk)
            if length>identity['sourceBytes']:raise ValueError('ASSETTO_SOURCE_SIZE_INVALID')
            digest.update(chunk);output.write(chunk)
    if length!=identity['sourceBytes'] or digest.hexdigest()!=identity['sourceSha256']:raise ValueError('ASSETTO_SOURCE_INTEGRITY_FAILED')
    with zipfile.ZipFile(archive) as package:
        entries=package.infolist();seen=set()
        if len(entries)>2000 or sum(e.file_size for e in entries)>50*1024**2:raise ValueError('ASSETTO_SOURCE_LIMIT')
        for entry in entries:
            path=PurePosixPath(entry.filename)
            if path in seen or path.is_absolute() or '..' in path.parts or '\\' in entry.filename or ':' in entry.filename or any(ord(c)<32 for c in entry.filename) or path.parts[0]!='AssettoServer-'+identity['sourceCommit'] or stat.S_ISLNK(entry.external_attr>>16) or path.suffix.lower() in {'.mp3','.ogg','.wav','.bmu','.wem','.bank','.flac','.opus','.mp4','.mid','.midi'}:raise ValueError('ASSETTO_SOURCE_ENTRY_INVALID')
            seen.add(path)
            if len(path.parts)==1:continue
            target=source.joinpath(*path.parts[1:])
            if entry.is_dir():target.mkdir(parents=True,exist_ok=True)
            else:
                target.parent.mkdir(parents=True,exist_ok=True)
                with package.open(entry) as inp,target.open('xb') as out:shutil.copyfileobj(inp,out,65536)
                os.chmod(target,0o644)
    patch=identity['patch'];path=source/patch['path'];text=path.read_text(encoding='utf-8-sig')
    if text.count(patch['before'])!=1:raise ValueError('ASSETTO_PATCH_IDENTITY_INVALID')
    path.write_text(text.replace(patch['before'],patch['after']),encoding='utf-8')
    tests=root/'test-src';shutil.copytree(source,tests)
    for relative,lock in json.loads((inputs/'test-locks.json').read_bytes()).items():
        if relative not in identity['projects']:raise ValueError('ASSETTO_PROJECT_IDENTITY_INVALID')
        (tests/relative/'packages.lock.json').write_text(json.dumps(lock,indent=2)+'\n',encoding='utf-8')
    for relative,lock in json.loads((inputs/'locks.json').read_bytes()).items():
        if relative not in identity['projects']:raise ValueError('ASSETTO_PROJECT_IDENTITY_INVALID')
        (source/relative/'packages.lock.json').write_text(json.dumps(lock,indent=2)+'\n',encoding='utf-8')
    shutil.copyfile(inputs/'identity.json',root/'identity.json');shutil.copyfile(inputs/'locks.json',root/'locks.json');shutil.copyfile(inputs/'test-locks.json',root/'test-locks.json')
    (root/'BUILD-TYRAVEX.txt').write_text('Reviewed AssettoServer GPL source build. Only the exact dependency patch recorded in identity.json is applied. Restore uses checked-in packages.lock.json content hashes and pinned SDK/runtime. Authentication and client ownership checks are unchanged. Retain the upstream LICENSE and provide these corresponding sources and build instructions when redistributing.\n')

if __name__=='__main__':prepare()
