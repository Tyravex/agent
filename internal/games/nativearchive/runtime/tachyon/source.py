"""Fetch only pinned upstream server code/text; no mixed client/JRE archive or media."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
from pathlib import Path,PurePosixPath
from urllib.parse import quote,urlsplit
from urllib.request import HTTPRedirectHandler,Request,build_opener
import zipfile

COMMIT='7e1ecdc04dcdd117112d2cb2b89fbba69e72d9b2'
PREFIX='https://raw.githubusercontent.com/Davwyn/TachyonsCE/'+COMMIT+'/server/'
JAR_SHA='37a9ba0349ec7f300449c18aa277e9747bd8c580c1567d79b50058a07fcacc70'
TEXT_EXTENSIONS={'.cfg','.sys','.shp','.dat','.xml','.xml2','.sprj','.mprj','.txt'}


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self,*_args):raise ValueError('TACHYON_SOURCE_REDIRECT_REJECTED')


def validate_identity(identity):
    rows=identity['files']
    if identity['sourceCommit']!=COMMIT or identity['noAudioPayload'] is not True or len(rows)!=503:
        raise ValueError('TACHYON_SOURCE_IDENTITY_INVALID')
    if len({row['path'] for row in rows})!=503 or sum(row['bytes'] for row in rows)!=1608395:
        raise ValueError('TACHYON_SOURCE_IDENTITY_INVALID')
    for row in rows:
        name=row['path'];parts=name.split('/')
        if (not name or ':' in name or '\\' in name or len(name.encode())>240
            or any(p in {'','.','..'} or p.lower() in {'music','audio','sound','sounds','sfx'} for p in parts)
            or type(row['bytes']) is not int or row['bytes']<1 or row['bytes']>1024**2
            or len(row['sha256'])!=64 or any(c not in 'abcdef0123456789' for c in row['sha256'])):
            raise ValueError('TACHYON_SOURCE_MEMBER_INVALID')
        if name=='TachyonsCEServer.jar':
            if row['bytes']!=677280 or row['sha256']!=JAR_SHA:raise ValueError('TACHYON_SOURCE_IDENTITY_INVALID')
        elif PurePosixPath(name).suffix.lower() not in TEXT_EXTENSIONS or row['bytes']>128*1024:
            raise ValueError('TACHYON_SOURCE_MEMBER_INVALID')
    return rows


def fetch(row):
    url=PREFIX+quote(row['path'],safe='/');value=urlsplit(url)
    if value.scheme!='https' or value.hostname!='raw.githubusercontent.com' or value.query or value.fragment:
        raise ValueError('TACHYON_SOURCE_ORIGIN_INVALID')
    with build_opener(NoRedirect()).open(Request(url,headers={'User-Agent':'Tyravex-Tachyon-server-builder/1','Accept-Encoding':'identity'}),timeout=45) as reply:
        if reply.status!=200 or reply.url!=url or reply.headers.get('Content-Encoding','identity')!='identity':
            raise ValueError('TACHYON_SOURCE_RESPONSE_INVALID')
        raw=reply.read(row['bytes']+1)
    if len(raw)!=row['bytes'] or hashlib.sha256(raw).hexdigest()!=row['sha256']:
        raise ValueError('TACHYON_SOURCE_CHECKSUM_INVALID')
    if row['path']!='TachyonsCEServer.jar':
        raw.decode('utf-8-sig',errors='strict')
        if b'\0' in raw:raise ValueError('TACHYON_SOURCE_MEMBER_INVALID')
    return row['path'],raw


def validate_jar(path,identity):
    rows={row['name']:row for row in identity['jarEntries']}
    if len(rows)!=598:raise ValueError('TACHYON_JAR_IDENTITY_INVALID')
    with zipfile.ZipFile(path) as archive:
        infos=archive.infolist()
        if len(infos)!=598 or set(archive.namelist())!=set(rows):raise ValueError('TACHYON_JAR_IDENTITY_INVALID')
        for info in infos:
            row=rows[info.filename]
            if info.flag_bits&1 or info.file_size!=row['bytes'] or info.file_size>1024**2:raise ValueError('TACHYON_JAR_IDENTITY_INVALID')
            raw=archive.read(info)
            if info.filename.endswith('.class'):
                if raw[:4]!=b'\xca\xfe\xba\xbe':raise ValueError('TACHYON_JAR_MEMBER_INVALID')
            elif info.filename not in {'META-INF/MANIFEST.MF','META-INF/LICENSE','META-INF/INDEX.LIST','META-INF/NOTICE'} and not info.is_dir():
                raise ValueError('TACHYON_JAR_MEMBER_INVALID')
    # The complete JAR digest pins the original class-registration behavior too.
    if hashlib.sha256(path.read_bytes()).hexdigest()!=JAR_SHA:raise ValueError('TACHYON_JAR_IDENTITY_INVALID')


def build(source=Path('/source'),output=Path('/opt/tyravex/tachyon')):
    raw=(source/'identity.json').read_bytes()
    if len(raw)>512*1024:raise ValueError('TACHYON_SOURCE_IDENTITY_INVALID')
    identity=json.loads(raw);rows=validate_identity(identity)
    output.mkdir(parents=True,exist_ok=False)
    # Every remote path belongs to the reviewed positive inventory; no remote script runs.
    with ThreadPoolExecutor(max_workers=4) as pool:
        for name,data in pool.map(fetch,rows):
            target=output/('server.jar' if name=='TachyonsCEServer.jar' else 'assets/'+name)
            target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(data)
    validate_jar(output/'server.jar',identity)
    (output/'.tyravex-identity.json').write_bytes(raw)
    (output/'TYRAVEX-NOTICE.txt').write_bytes(b'Original pinned Tachyons CE standalone server and server text inputs, fetched directly from upstream. No client, audio, Windows launcher or obsolete JRE. Original JAR dependency notices are retained. The agent provides fixed PTY console and lifecycle adapters without modifying original game code.\n')


if __name__=='__main__':build()
