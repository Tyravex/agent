"""Build only immutable reviewed server packages; never execute npm lifecycle hooks."""
import hashlib,json,os,pathlib,subprocess,tarfile,urllib.request,urllib.parse

def trusted(url):
 value=urllib.parse.urlsplit(url)
 if value.scheme!="https" or value.hostname not in ("nodejs.org","factorio.com","dl.factorio.com") or value.username or value.password or value.port not in (None,443):raise ValueError("CLUSTERIO_DOWNLOAD_HOST")
 return url
class Redirect(urllib.request.HTTPRedirectHandler):
 max_redirections=5
 def redirect_request(self,request,fp,code,msg,headers,newurl):return super().redirect_request(request,fp,code,msg,headers,trusted(newurl))
ROOT=pathlib.Path('/opt/tyravex/clusterio')
NODE=('https://nodejs.org/dist/v24.24.0/node-v24.24.0-linux-x64.tar.xz','e18f625c59096773a08eabc889e41a9b44a265478ca3ad36441b66f8216dde17',32331820)
FACTORIO=('https://factorio.com/get-download/2.1.28/headless/linux64','5f207455970c4cfb9eee40c258c08122c7544a2b1f2bcf9d02bb94d901c33cbb',62999124)
def extract(spec,destination,skip_links=()):
 url,digest,size=spec;archive=pathlib.Path('/tmp/'+digest+'.tar.xz');actual=hashlib.sha256();count=0
 with urllib.request.build_opener(Redirect()).open(urllib.request.Request(trusted(url),headers={'User-Agent':'Tyravex-native-headless-review'}),timeout=60) as response,archive.open('xb') as output:
  trusted(response.url)
  while block:=response.read(1024*1024):
   count+=len(block)
   if count>size:raise ValueError('CLUSTERIO_ARCHIVE_SIZE')
   actual.update(block);output.write(block)
 if count!=size or actual.hexdigest()!=digest:raise ValueError('CLUSTERIO_ARCHIVE_IDENTITY')
 with tarfile.open(archive,'r:xz') as tar:
  members=tar.getmembers();total=0
  if len(members)>8000:raise ValueError('CLUSTERIO_ARCHIVE_ENTRIES')
  for item in members:
   path=pathlib.PurePosixPath(item.name)
   if path.is_absolute() or '..' in path.parts or not path.parts:raise ValueError('CLUSTERIO_ARCHIVE_PATH')
   if item.issym() and (item.name,item.linkname) in skip_links:continue
   if not (item.isfile() or item.isdir()):raise ValueError('CLUSTERIO_ARCHIVE_TYPE')
   if any(x in path.name.lower() for x in ('.mp3','.ogg','.wav','.bmu','.flac','.m4a','.opus')):raise ValueError('CLUSTERIO_UNEXPECTED_AUDIO')
   target=destination.joinpath(*path.parts)
   if item.isdir():target.mkdir(parents=True,exist_ok=True);continue
   total+=item.size
   if total>536870912:raise ValueError('CLUSTERIO_ARCHIVE_UNPACK_LIMIT')
   target.parent.mkdir(parents=True,exist_ok=True)
   with tar.extractfile(item) as source,target.open('xb') as output:
    while block:=source.read(1024*1024):output.write(block)
   target.chmod(0o755 if item.mode&0o111 else 0o644)
 archive.unlink()
def build():
 ROOT.mkdir(parents=True,exist_ok=False)
 links=[('node-v24.24.0-linux-x64/bin/'+name,'../lib/node_modules/'+target) for name,target in [('corepack','corepack/dist/corepack.js'),('npm','npm/bin/npm-cli.js'),('npx','npm/bin/npx-cli.js')]]
 extract(NODE,ROOT,links);extract(FACTORIO,ROOT)
 app=ROOT/'app';app.mkdir();lock=pathlib.Path('/source/package-lock.json').read_bytes();package=pathlib.Path('/source/package.json').read_bytes()
 expected=json.loads(pathlib.Path('/source/identity.json').read_bytes())
 if hashlib.sha256(lock).hexdigest()!=expected['lockSha256'] or hashlib.sha256(package).hexdigest()!=expected['packageSha256']:raise ValueError('CLUSTERIO_NPM_LOCK_IDENTITY')
 data=json.loads(lock)
 for name,entry in data['packages'].items():
  if name and (not entry.get('resolved','').startswith('https://registry.npmjs.org/') or not entry.get('integrity','').startswith('sha512-')):raise ValueError('CLUSTERIO_PACKAGE_SOURCE')
 (app/'package.json').write_bytes(package);(app/'package-lock.json').write_bytes(lock)
 node=ROOT/'node-v24.24.0-linux-x64/bin/node';npm=ROOT/'node-v24.24.0-linux-x64/lib/node_modules/npm/bin/npm-cli.js'
 env=dict(os.environ,PATH=str(node.parent)+':'+os.environ['PATH'],HOME='/tmp',NPM_CONFIG_CACHE='/tmp/npm-cache',NODE_ENV='production')
 subprocess.run([str(node),str(npm),'ci','--ignore-scripts','--no-audit','--fund=false','--omit=dev'],cwd=app,env=env,check=True,timeout=240)
 for name in ('controller','host','ctl'):
  manifest=json.loads((app/f'node_modules/@clusterio/{name}/package.json').read_bytes())
  if manifest['version']!='2.1.2':raise ValueError('CLUSTERIO_PACKAGE_VERSION')
 binary=ROOT/'factorio/bin/x64/factorio';binary.rename(binary.with_name('factorio-native'))
 binary.write_bytes(pathlib.Path('/source/factorio_wrapper.py').read_bytes());binary.chmod(0o755)
 for p in ROOT.rglob('*'):
  if p.is_file() and not p.is_symlink():p.chmod(0o755 if p.stat().st_mode&0o111 else 0o644)
 (ROOT/'.tyravex-identity.json').write_text(json.dumps(expected,sort_keys=True)+'\n')
 print('CLUSTERIO_IMMUTABLE_RUNTIME_BUILT',flush=True)
if __name__=='__main__':build()
