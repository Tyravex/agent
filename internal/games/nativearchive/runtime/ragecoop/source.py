"""Fetch only the compiled, original server-source inventory; no client archive."""
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler,Request,build_opener
import hashlib
import json
import shutil
import stat
import zipfile

SOURCE_COMMIT='564d1467f63183aecb90c935233eda071916b846'
URL='https://github.com/Tyravex/tyravex-eggs/releases/download/tyravex.ragecoop.server-v1.0.0/ragecoop-1.5.4.7-server-source.zip'
SHA='02316d6f02ac2ac501aa4df3940780c8f841ba744f51b2e529dc0445d56aaa1e'
SIZE=521585
TEXT_EXTENSIONS={'.c','.cpp','.h','.py','.txt','.cmake','.in','.toolchain','.s','.m','.mm','.json','.lua','.md'}

def trusted(url):
    value=urlsplit(url)
    if (value.scheme!='https' or value.hostname not in {'github.com','release-assets.githubusercontent.com'}
        or value.port not in (None,443) or value.username or value.password or value.fragment
        or (value.hostname=='github.com' and url!=URL)):
        raise ValueError('RAGECOOP_SOURCE_ORIGIN_INVALID')
    return url

class Redirect(HTTPRedirectHandler):
    max_redirections=3
    def redirect_request(self,request,fp,code,message,headers,url):
        return super().redirect_request(request,fp,code,message,headers,trusted(url))

def validate_identity(identity):
    expected=identity['package'];rows=identity['files']
    if (identity['sourceCommit']!=SOURCE_COMMIT or identity['noAudioPayload'] is not True
        or expected!={'url':URL,'format':'zip','bytes':SIZE,'sha256':SHA,'maxEntries':58,'maxUnpackedBytes':1417532}
        or len(rows)!=58 or len({row['path'] for row in rows})!=58
        or sum(row['bytes'] for row in rows)!=1417532):
        raise ValueError('RAGECOOP_SOURCE_IDENTITY_INVALID')
    for row in rows:
        name=row['path'];parts=name.split('/')
        if (not name or len(name.encode())>240 or '\\' in name or ':' in name or any(ord(c)<32 for c in name)
            or any(p in {'','.','..','music','audio','sound','sounds'} for p in parts)
            or type(row['bytes']) is not int or not 0<=row['bytes']<=2*1024**2
            or len(row['sha256'])!=64 or any(c not in 'abcdef0123456789' for c in row['sha256'])):
            raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
        if row['kind']=='library':
            if name not in {'source/libs/Lidgren.Network.dll','source/libs/ScriptHookVDotNet3.dll'}:raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
        elif row['kind']=='source':
            if not name.startswith('source/') or not (name.endswith('.cs') or name=='source/LICENSE'):raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
        elif row['kind']=='notice':
            if not name.startswith('notices/') or Path(name).suffix.lower() not in {'.txt','.md',''}:raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
        else:raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
    return {row['path']:row for row in rows}

def fetch(target):
    request=Request(trusted(URL),headers={'User-Agent':'Tyravex-RAGECOOP-builder/1','Accept-Encoding':'identity'})
    with build_opener(Redirect()).open(request,timeout=60) as response:
        trusted(response.url)
        if response.status!=200 or response.headers.get('Content-Encoding','identity')!='identity':raise ValueError('RAGECOOP_SOURCE_RESPONSE_INVALID')
        raw=response.read(SIZE+1)
    if len(raw)!=SIZE or hashlib.sha256(raw).hexdigest()!=SHA:raise ValueError('RAGECOOP_SOURCE_CHECKSUM_INVALID')
    target.write_bytes(raw)

def extract(identity,package,output):
    rows=validate_identity(identity)
    raw=package.read_bytes()
    if len(raw)!=SIZE or hashlib.sha256(raw).hexdigest()!=SHA:raise ValueError('RAGECOOP_SOURCE_CHECKSUM_INVALID')
    with zipfile.ZipFile(package) as archive:
        entries=archive.infolist();seen=set()
        if len(entries)!=58 or sum(e.file_size for e in entries)!=1417532:raise ValueError('RAGECOOP_SOURCE_ARCHIVE_INVALID')
        # Inspect the complete small inventory and every member hash before writes.
        contents=[]
        for entry in entries:
            row=rows.get(entry.filename)
            if (row is None or entry.filename in seen or entry.orig_filename!=entry.filename or entry.flag_bits&1
                or not stat.S_ISREG(entry.external_attr>>16) or entry.file_size!=row['bytes']):
                raise ValueError('RAGECOOP_SOURCE_ARCHIVE_INVALID')
            seen.add(entry.filename);data=archive.read(entry)
            if hashlib.sha256(data).hexdigest()!=row['sha256']:raise ValueError('RAGECOOP_SOURCE_MEMBER_CHECKSUM_INVALID')
            if row['kind']!='library':
                data.decode('utf-8',errors='strict')
                if b'\0' in data:raise ValueError('RAGECOOP_SOURCE_MEMBER_INVALID')
            contents.append((entry.filename,data))
    output.mkdir(exist_ok=False)
    for name,data in contents:
        target=output.joinpath(*name.split('/'));target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(data)

def prepare_build(output, recipe_source):
    # Only compiled-in project metadata and the bounded lifecycle entry are added.
    # Original game implementation and its authentication remain unchanged.
    source=output/'source';build=output/'build-source'
    shutil.copytree(source,build)
    for project,name in [('RageCoop.Core','core.csproj'),('RageCoop.Server','server.csproj')]:
        shutil.copyfile(recipe_source/name,build/project/(project+'.csproj'))
        shutil.copyfile(recipe_source/(project+'.packages.lock.json'),build/project/'packages.lock.json')
    shutil.copyfile(recipe_source/'TyravexHost.cs',build/'RageCoop.Server/TyravexHost.cs')
    (output/'TYRAVEX-SERVER-ONLY-NOTICE.txt').write_bytes(b'Tyravex source-only RAGECOOP build: fixed .NET 10 project metadata and lifecycle entry point, unchanged original server implementation and authentication, no client, media, native loader or automatic resource downloads. Upstream tag 1.5.4.7 source contains assembly metadata 1.5.4.5; compatible protocol is 1.5.4. Original source, notices and pinned inputs are retained.\n')

def build(source=Path('/source'),output=Path('/opt/ragecoop-build')):
    identity_raw=(source/'identity.json').read_bytes()
    if len(identity_raw)>256*1024:raise ValueError('RAGECOOP_SOURCE_IDENTITY_INVALID')
    identity=json.loads(identity_raw);validate_identity(identity)
    package=source/'server-source.zip';fetch(package);extract(identity,package,output);package.unlink()
    prepare_build(output,source)
    (output/'identity.json').write_bytes(identity_raw)

if __name__=='__main__':build()
