"""Build inputs are compiled into the agent; no catalog-selected URL or audio package is accepted."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler,Request,build_opener
import hashlib,io,json,shutil,struct,zipfile,zlib

SOURCE=Path('/source');BUILD=Path('/opt/nzp-build')
ALLOWED={'raw.githubusercontent.com','github.com','codeload.github.com','release-assets.githubusercontent.com','objects.githubusercontent.com'}
def trusted(url):
    value=urlsplit(url)
    if value.scheme!='https' or value.hostname not in ALLOWED or value.port not in (None,443) or value.username or value.password or value.fragment:raise ValueError('NZP_SOURCE_HOST_INVALID')
    return url
class Redirect(HTTPRedirectHandler):
    max_redirections=5
    def redirect_request(self,request,fp,code,msg,headers,url):return super().redirect_request(request,fp,code,msg,headers,trusted(url))
def fetch(url,maximum,expected,status=200,byte_range=None):
    headers={'User-Agent':'Tyravex-NZP-source-builder/1'}
    if byte_range:headers['Range']='bytes='+str(byte_range[0])+'-'+str(byte_range[1])
    with build_opener(Redirect()).open(Request(trusted(url),headers=headers),timeout=40) as response:
        trusted(response.url)
        if response.status!=status:raise ValueError('NZP_SOURCE_RESPONSE_INVALID')
        if byte_range and response.headers.get('Content-Range')!=f'bytes {byte_range[0]}-{byte_range[1]}/{byte_range[2]}':raise ValueError('NZP_SOURCE_RANGE_INVALID')
        data=response.read(maximum+1)
    if len(data)!=maximum or hashlib.sha256(data).hexdigest()!=expected:raise ValueError('NZP_SOURCE_INTEGRITY_INVALID')
    return data
def safe_path(root,name):
    path=Path(name)
    if path.is_absolute() or any(v in ('','..','.') for v in name.split('/')) or '\\' in name or ':' in name or len(name)>240:raise ValueError('NZP_SOURCE_PATH_INVALID')
    result=root/path;result.parent.mkdir(parents=True,exist_ok=True);return result
def populate(row):
    root=BUILD/row['destination']
    data=fetch(row['url'],row['bytes'],row['sha256'])
    safe_path(root,row['path']).write_bytes(data)
def build():
    identity=json.loads((SOURCE/'identity.json').read_bytes())
    sources=json.loads((SOURCE/'source-files.json').read_bytes())
    assets=json.loads((SOURCE/'server-files.json').read_bytes())
    if len(sources)!=identity['sourceFileCount'] or len(assets)!=identity['serverFileCount'] or len(sources)>400 or len(assets)>400:raise ValueError('NZP_COMPILED_FILE_LIST_INVALID')
    BUILD.mkdir(exist_ok=False)
    with ThreadPoolExecutor(max_workers=4) as executor:list(executor.map(populate,sources+assets))
    # Moving upstream tags are provenance only: the reviewed server-only inputs ship with the agent.
    def bundled(name, maximum, expected):
        if name not in {'vendor/ndu-map.zip','vendor/quakec-standard.zip','vendor/quakec-source.zip'}:raise ValueError('NZP_BUNDLED_PATH_INVALID')
        raw=(SOURCE/name).read_bytes()
        if len(raw)!=maximum or hashlib.sha256(raw).hexdigest()!=expected:raise ValueError('NZP_BUNDLED_INTEGRITY_INVALID')
        return raw
    row=identity['map'];bundle=row['vendored'];data=bundled(bundle['path'],bundle['bytes'],bundle['sha256'])
    with zipfile.ZipFile(io.BytesIO(data)) as package:
        members=package.infolist()
        if len(members)!=1 or members[0].filename!=row['name'] or members[0].file_size!=row['bytes']:raise ValueError('NZP_MAP_MEMBER_INVALID')
        payload=package.read(members[0])
        if len(payload)!=row['bytes'] or hashlib.sha256(payload).hexdigest()!=row['sha256']:raise ValueError('NZP_MAP_INTEGRITY_INVALID')
        safe_path(BUILD/'server',row['name']).write_bytes(payload)
    qc=identity['quakec'];archive=bundled(qc['vendored'],qc['bytes'],qc['sha256'])
    with zipfile.ZipFile(io.BytesIO(archive)) as package:
        members=package.infolist()
        if len(members)!=1 or members[0].filename!='progs.dat' or members[0].file_size!=qc['progsBytes']:raise ValueError('NZP_QUAKEC_ARCHIVE_INVALID')
        raw=package.read(members[0])
        if hashlib.sha256(raw).hexdigest()!=qc['progsSha256']:raise ValueError('NZP_QUAKEC_INTEGRITY_INVALID')
        safe_path(BUILD/'server','nzp/progs.dat').write_bytes(raw)
    source=bundled(qc['vendoredSource'],qc['sourceBytes'],qc['sourceSha256'])
    safe_path(BUILD,'corresponding-source/quakec.zip').write_bytes(source)
    safe_path(BUILD,'corresponding-source/quakec-binary.zip').write_bytes(archive)
    shutil.copytree(SOURCE/'vendor',BUILD/'corresponding-source/server-inputs')
    shutil.copytree(BUILD/'source-original',BUILD/'src')
    for name in ['cJSON.c','cJSON.h','cJSON-LICENSE']:shutil.copyfile(BUILD/'cjson'/name,BUILD/'src/source/qcvm'/name)
    patch=json.loads((SOURCE/'source-patch.json').read_bytes())
    for change in patch:
        target=BUILD/'src'/change['file'];text=target.read_text(encoding='utf-8')
        if text.count(change['before'])!=1:raise ValueError('NZP_PATCH_TARGET_INVALID')
        text=text.replace(change['before'],change['after'])
        target.write_bytes(text.encode())
    for filename,destination in [('dedicated-posix.h','src/source/platform/sdl/tyravex_dedicated_posix.h'),('dedicated-io-test.c.in','src/dedicated-io-test.c'),('build-info.h','src/build/sdl/_build_info.h')]:
        safe_path(BUILD,destination).write_bytes((SOURCE/filename).read_bytes())
    for filename in ['identity.json','source-files.json','server-files.json','source-patch.json']:shutil.copyfile(SOURCE/filename,BUILD/filename)
    print('NZP_REVIEWED_SOURCE_AND_SERVER_FILES_VERIFIED',flush=True)
if __name__=='__main__':build()
