"""Fetch only the pinned OpenRA source and reviewed dependency locks for an image build."""
import base64, bz2, hashlib, io, json, os, shutil, tarfile, zlib
from pathlib import Path, PurePosixPath
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener

URL='https://github.com/OpenRA/OpenRA/releases/download/playtest-20261026/OpenRA-playtest-20261026-source.tar.bz2'
BYTES=36820794
SHA256='72d51efe388542954caccec90309a044564ebe7811b9acdfaef904400f11ea16'
LOCKS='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'

def trusted(url):
    value=urlsplit(url)
    if (value.scheme!='https' or value.hostname not in {'github.com','release-assets.githubusercontent.com','objects.githubusercontent.com'}
            or value.username or value.password or value.port not in (None,443) or value.fragment):
        raise ValueError('OPENRA_SOURCE_HOST_INVALID')
    return url

class Redirect(HTTPRedirectHandler):
    max_redirections=5
    def redirect_request(self,req,fp,code,msg,headers,newurl):
        return super().redirect_request(req,fp,code,msg,headers,trusted(newurl))

def prepare(root):
    root=Path(root)
    root.mkdir(mode=0o755)
    archive=root.parent/'openra-source.tar.bz2'
    digest=hashlib.sha256(); count=0
    with build_opener(Redirect()).open(Request(trusted(URL),headers={'User-Agent':'Tyravex-OpenRA-builder/1'}),timeout=30) as inp, archive.open('xb') as out:
        trusted(inp.url)
        if inp.status!=200:raise ValueError('OPENRA_SOURCE_DOWNLOAD_FAILED')
        while chunk:=inp.read(65536):
            count+=len(chunk)
            if count>BYTES:raise ValueError('OPENRA_SOURCE_SIZE_INVALID')
            digest.update(chunk);out.write(chunk)
    if count!=BYTES or digest.hexdigest()!=SHA256:raise ValueError('OPENRA_SOURCE_INTEGRITY_FAILED')
    with tarfile.open(archive,'r:bz2') as package:
        members=package.getmembers()
        if len(members)>5000 or sum(m.size for m in members)>128*1024**2:raise ValueError('OPENRA_SOURCE_LIMIT')
        seen=set()
        for member in members:
            path=PurePosixPath(member.name)
            if (path.is_absolute() or '..' in path.parts or '\\' in member.name or ':' in member.name
                    or any(ord(c)<32 for c in member.name) or member.name in seen or member.issparse()
                    or not(member.isdir() or member.isreg())):raise ValueError('OPENRA_SOURCE_PATH_INVALID')
            seen.add(member.name)
            # Dedicated servers were tested without these client sounds. Never download original game content.
            if path.suffix.lower() in {'.aud','.wav','.ogg','.mp3','.flac','.mid','.midi','.wma'}:continue
            target=root.joinpath(*path.parts)
            if member.isdir():target.mkdir(parents=True,exist_ok=True)
            else:
                target.parent.mkdir(parents=True,exist_ok=True)
                with package.extractfile(member) as inp,target.open('xb') as out:shutil.copyfileobj(inp,out,65536)
                os.chmod(target,0o644)
    if (root/'VERSION').read_text(encoding='utf-8').strip()!='playtest-20261026' or not(root/'COPYING').is_file():
        raise ValueError('OPENRA_SOURCE_VERSION_INVALID')
    locks=json.loads(zlib.decompress(base64.b64decode(LOCKS)))
    expected={'OpenRA.Server','OpenRA.Game','OpenRA.Mods.Common','OpenRA.Mods.Cnc','OpenRA.Mods.D2k'}
    if set(locks)!=expected:raise ValueError('OPENRA_DEPENDENCY_LOCK_INVALID')
    for project,data in locks.items():
        (root/project/'packages.lock.json').write_text(json.dumps(data,indent=2)+'\n',encoding='utf-8')
    (root/'NuGet.Tyravex.Config').write_text('<?xml version="1.0" encoding="utf-8"?><configuration><packageSources><clear/><add key="nuget.org" value="https://api.nuget.org/v3/index.json"/></packageSources></configuration>',encoding='utf-8')
    (root/'.tyravex-openra-source.json').write_text(json.dumps({'version':'playtest-20261026','sha256':SHA256,'bytes':BYTES}),encoding='utf-8')
    archive.unlink()

if __name__=='__main__':prepare('/opt/openra')
