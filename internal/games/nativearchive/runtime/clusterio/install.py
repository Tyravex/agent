"""Seed a service without copying executables or credentials into the editable project."""
import hashlib,json,os,pathlib,shutil,sys,tempfile
def install(recipe,root=pathlib.Path('/app'),source=pathlib.Path('/opt/tyravex/clusterio')):
 if recipe['id']!='clusterio' or recipe['eggKey']!='tyravex.clusterio.standalone' or recipe['artifact']['sha256']!='e18f625c59096773a08eabc889e41a9b44a265478ca3ad36441b66f8216dde17' or recipe['binary']!='bin/clusterio':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
 identity=source/'.tyravex-identity.json'
 if identity.is_symlink() or identity.stat().st_size>4096:raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
 data=json.loads(identity.read_bytes())
 if data['clusterio']!='2.1.2' or data['node']!='24.24.0' or data['factorio']!='2.1.28':raise ValueError('NATIVE_ARTIFACT_IDENTITY_INVALID')
 project=root/'project'
 def empty():
  if project.is_symlink() or project.exists() and (not project.is_dir() or any(project.iterdir())):raise ValueError('NATIVE_ARCHIVE_EXISTING_PROJECT')
 empty();os.umask(0o077)
 with tempfile.TemporaryDirectory(prefix='.clusterio-install-',dir=root) as temporary:
  target=pathlib.Path(temporary)/'project';(target/'bin').mkdir(parents=True);(target/'instances').mkdir();(target/'mods').mkdir()
  (target/'bin/clusterio').write_text('# Managed by the compiled Clusterio supervisor; no editable executable runs.\n')
  (target/'.clusterio-runtime.json').write_text(json.dumps(data,sort_keys=True)+'\n');empty();os.rename(target,project)
 print('NATIVE_ARCHIVE_INSTALL_COMPLETE',flush=True)
if __name__=='__main__':
 try:install(json.loads(sys.argv[1]))
 except Exception:
  print('NATIVE_ARCHIVE_INSTALL_FAILED',file=sys.stderr);raise SystemExit(1)
