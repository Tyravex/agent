"""Fetch only the compiled, original server-source/map inventory; no client archive."""
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler,Request,build_opener
import hashlib
import json
import shutil
import stat
import zipfile

SOURCE_COMMIT='4fc25a17fef3e6c2bf4d52b0421e0d69ecaa1e79'
MAPS_COMMIT='1d3401a37a3334e311faf18a22aeff0e0ac9ee65'
URL='https://github.com/Tyravex/tyravex-eggs/releases/download/tyravex.teeworlds.server-v1.0.0/teeworlds-0.7.5-server-source.zip'
SHA='585f5888faad7f38290008e5ce487f970787b94ac417afa39f1de5ae9ffcddb9'
SIZE=919346
TEXT_EXTENSIONS={'.c','.cpp','.h','.py','.txt','.cmake','.in','.toolchain','.s','.m','.mm','.json','.lua','.md'}

def trusted(url):
    value=urlsplit(url)
    if (value.scheme!='https' or value.hostname not in {'github.com','release-assets.githubusercontent.com'}
        or value.port not in (None,443) or value.username or value.password or value.fragment
        or (value.hostname=='github.com' and url!=URL)):
        raise ValueError('TEE_SOURCE_ORIGIN_INVALID')
    return url

class Redirect(HTTPRedirectHandler):
    max_redirections=3
    def redirect_request(self,request,fp,code,message,headers,url):
        return super().redirect_request(request,fp,code,message,headers,trusted(url))

def validate_identity(identity):
    expected=identity['package'];rows=identity['files']
    if (identity['sourceCommit']!=SOURCE_COMMIT or identity['mapsCommit']!=MAPS_COMMIT or identity['noAudioPayload'] is not True
        or expected!={'url':URL,'format':'zip','bytes':SIZE,'sha256':SHA,'maxEntries':362,'maxUnpackedBytes':3220739}
        or len(rows)!=362 or len({row['path'] for row in rows})!=362
        or sum(row['bytes'] for row in rows)!=3220739):
        raise ValueError('TEE_SOURCE_IDENTITY_INVALID')
    for row in rows:
        name=row['path'];parts=name.split('/')
        if (not name or len(name.encode())>240 or '\\' in name or ':' in name or any(ord(c)<32 for c in name)
            or any(p in {'','.','..','music','audio','sound','sounds'} for p in parts)
            or type(row['bytes']) is not int or not 0<=row['bytes']<=1024**2
            or len(row['sha256'])!=64 or any(c not in 'abcdef0123456789' for c in row['sha256'])):
            raise ValueError('TEE_SOURCE_MEMBER_INVALID')
        if row['kind']=='map':
            if name not in {'data/maps/dm1.map','data/maps/ctf1.map'}:raise ValueError('TEE_SOURCE_MEMBER_INVALID')
        elif row['kind']=='source':
            if not name.startswith('source/') or (Path(name).suffix.lower() not in TEXT_EXTENSIONS and name not in {'source/CMakeLists.txt','source/.gitmodules'}):
                raise ValueError('TEE_SOURCE_MEMBER_INVALID')
        else:raise ValueError('TEE_SOURCE_MEMBER_INVALID')
    return {row['path']:row for row in rows}

def fetch(target):
    request=Request(trusted(URL),headers={'User-Agent':'Tyravex-Teeworlds-builder/1','Accept-Encoding':'identity'})
    with build_opener(Redirect()).open(request,timeout=60) as response:
        trusted(response.url)
        if response.status!=200 or response.headers.get('Content-Encoding','identity')!='identity':raise ValueError('TEE_SOURCE_RESPONSE_INVALID')
        raw=response.read(SIZE+1)
    if len(raw)!=SIZE or hashlib.sha256(raw).hexdigest()!=SHA:raise ValueError('TEE_SOURCE_CHECKSUM_INVALID')
    target.write_bytes(raw)

def extract(identity,package,output):
    rows=validate_identity(identity)
    raw=package.read_bytes()
    if len(raw)!=SIZE or hashlib.sha256(raw).hexdigest()!=SHA:raise ValueError('TEE_SOURCE_CHECKSUM_INVALID')
    with zipfile.ZipFile(package) as archive:
        entries=archive.infolist();seen=set()
        if len(entries)!=362 or sum(e.file_size for e in entries)!=3220739:raise ValueError('TEE_SOURCE_ARCHIVE_INVALID')
        # Inspect the complete small inventory and every member hash before writes.
        contents=[]
        for entry in entries:
            row=rows.get(entry.filename)
            if (row is None or entry.filename in seen or entry.orig_filename!=entry.filename or entry.flag_bits&1
                or not stat.S_ISREG(entry.external_attr>>16) or entry.file_size!=row['bytes']):
                raise ValueError('TEE_SOURCE_ARCHIVE_INVALID')
            seen.add(entry.filename);data=archive.read(entry)
            if hashlib.sha256(data).hexdigest()!=row['sha256']:raise ValueError('TEE_SOURCE_MEMBER_CHECKSUM_INVALID')
            if row['kind']=='source':
                data.decode('utf-8',errors='strict')
                if b'\0' in data:raise ValueError('TEE_SOURCE_MEMBER_INVALID')
            contents.append((entry.filename,data))
    output.mkdir(exist_ok=False)
    for name,data in contents:
        target=output.joinpath(*name.split('/'));target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(data)

def prepare_build(output):
    source=output/'source';build=output/'build-source'
    shutil.copytree(source,build)
    path=build/'CMakeLists.txt';raw=path.read_text(encoding='utf-8')
    original='foreach(datafile ${DATA})\n'
    if raw.count(original)!=1:raise ValueError('TEE_SOURCE_BUILD_LAYOUT_INVALID')
    replacement=original+'  # Tyravex server-only packaging: no omitted client media is copied.\n  if(NOT EXISTS "${datafile}")\n    continue()\n  endif()\n'
    path.write_bytes(raw.replace(original,replacement).encode())
    (output/'TYRAVEX-SERVER-ONLY-NOTICE.txt').write_bytes(b'This source copy has a packaging-only CMake adjustment: absent client media is not copied. Engine code and authentication are unchanged. Original upstream code license and attribution are retained. The unmodified source identities are recorded separately.\n')

def build(source=Path('/source'),output=Path('/opt/tee-build')):
    identity_raw=(source/'identity.json').read_bytes()
    if len(identity_raw)>256*1024:raise ValueError('TEE_SOURCE_IDENTITY_INVALID')
    identity=json.loads(identity_raw);validate_identity(identity)
    package=source/'server-source.zip';fetch(package);extract(identity,package,output);package.unlink()
    prepare_build(output)
    (output/'identity.json').write_bytes(identity_raw)

if __name__=='__main__':build()
