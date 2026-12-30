import io
import os
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import time
import unittest
import zipfile
import zlib

from configuration.mindustry import sanitize_mindustry_settings
from extraction_jar import extract_jar_verified
from install import safe_member_name
from mindustry_supervisor import mindustry_save_stamp


def record(key, value):
    raw=key.encode(); data=value.encode()
    return struct.pack('>H', len(raw))+raw+b'\x04'+struct.pack('>H',len(data))+data


class MindustryBoundary(unittest.TestCase):
    def test_owner_records_preserved_and_startup_commands_removed(self):
        owner=record('owner-option', 'kept')
        unsafe=record('startCommands', 'config port 1,exit')
        previous=struct.pack('>i',2)+owner+unsafe
        result=sanitize_mindustry_settings(previous,'32170')
        self.assertIn(owner,result);self.assertNotIn(b'config port 1',result)
        self.assertIn(struct.pack('>i',32170),result)
        self.assertEqual(sanitize_mindustry_settings(result,'32170'),result)
        self.assertEqual(sanitize_mindustry_settings(zlib.compress(previous),'32170'),result)

    def test_reject_invalid_settings_without_evaluation(self):
        duplicate=record('owner','x')
        for value in [b'\0\0\0\0',b'\xff'*4,struct.pack('>i',2)+duplicate*2,
                      struct.pack('>i',1)+duplicate+b'trailing',zlib.compress(b'A'*200000),
                      zlib.compress(struct.pack('>i',1)+duplicate)+b'junk']:
            with self.subTest(value=value[:10]),self.assertRaises(ValueError):
                sanitize_mindustry_settings(value,'32170')

    def test_jar_is_validated_without_extracting_classes(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);archive=root/'archive';target=root/'target';target.mkdir()
            with zipfile.ZipFile(archive,'w') as z:
                z.writestr('META-INF/MANIFEST.MF','Main-Class: mindustry.server.ServerLauncher\n')
                z.writestr('mindustry/server/ServerLauncher.class',b'reviewed-placeholder')
            artifact={'maxEntries':10,'maxUnpackedBytes':1024}
            extract_jar_verified(archive,target,artifact,'server.jar',safe_member_name)
            self.assertEqual(list(target.iterdir()),[target/'server.jar'])
            self.assertEqual((target/'server.jar').stat().st_mode & 0o777,0o644)
            with self.assertRaises(FileExistsError):
                extract_jar_verified(archive,target,artifact,'server.jar',safe_member_name)

    def test_jar_rejects_wrong_launcher_traversal_and_bombs(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);target=root/'target';target.mkdir()
            for name,main,limit in [('safe','Other',1024),('../escape','mindustry.server.ServerLauncher',1024),('safe','mindustry.server.ServerLauncher',2)]:
                archive=root/'archive'
                with zipfile.ZipFile(archive,'w') as z:
                    z.writestr('META-INF/MANIFEST.MF','Main-Class: '+main+'\n')
                    z.writestr(name,b'x')
                with self.assertRaises(ValueError):
                    extract_jar_verified(archive,target,{'maxEntries':10,'maxUnpackedBytes':limit},'server.jar',safe_member_name)
                self.assertFalse(any(target.iterdir()))

    def test_limbo_jar_entrypoint_remains_an_explicit_allowlist(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);archive=root/'archive';target=root/'target';target.mkdir()
            with zipfile.ZipFile(archive,'w') as z:
                z.writestr('META-INF/MANIFEST.MF','Main-Class: com.loohp.limbo.Limbo\r\n')
            artifact={'maxEntries':10,'maxUnpackedBytes':1024,'mainClass':'Unknown.Class'}
            with self.assertRaises(ValueError):
                extract_jar_verified(archive,target,artifact,'server.jar',safe_member_name)
            self.assertFalse(any(target.iterdir()))
            artifact['mainClass']='com.loohp.limbo.Limbo'
            extract_jar_verified(archive,target,artifact,'server.jar',safe_member_name)
            self.assertEqual((target/'server.jar').read_bytes(),archive.read_bytes())

    def test_linked_save_never_proves_success(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);(root/'config/saves').mkdir(parents=True)
            outside=root/'outside';outside.write_bytes(b'owner')
            (root/'config/saves/tyravex.msav').symlink_to(outside)
            self.assertIsNone(mindustry_save_stamp(root))

    def test_safe_configuration_and_saved_world_selection(self):
        namespace={}
        games=Path(__file__).resolve().parents[1]
        exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
        exec((Path(__file__).parent/'configuration/mindustry.py').read_text(),namespace)
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);values={'SERVER_NAME':'Owner name'}
            configure=namespace['configure_mindustry']
            self.assertEqual(configure(root,values,'32170'),'host')
            settings=root/'config/settings.bin';backup=root/'config/settings_backup.bin'
            self.assertEqual(settings.read_bytes(),backup.read_bytes())
            save=root/'config/saves/tyravex.msav';save.write_bytes(b'owner world')
            self.assertEqual(configure(root,values,'32170'),'load tyravex')
            settings.write_bytes(b'invalid owner data')
            with self.assertRaises(ValueError):configure(root,values,'32170')
            self.assertEqual(settings.read_bytes(),b'invalid owner data')
            settings.unlink();settings.symlink_to(save)
            with self.assertRaises(OSError):configure(root,values,'32170')
            self.assertEqual(save.read_bytes(),b'owner world')
            with self.assertRaises(ValueError):configure(root,{'SERVER_NAME':'bad,exit'},'32170')

    def test_save_ack_before_exit_and_detach_input(self):
        self.run_supervisor(True)

    def test_failed_save_keeps_child_running(self):
        self.run_supervisor(False)

    def run_supervisor(self, acknowledge):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);(root/'config/saves').mkdir(parents=True)
            child=root/'fake.py'
            child.write_text('''import sys,pathlib
root=pathlib.Path(sys.argv[1])
for line in sys.stdin:
 if line.strip()=='save tyravex':
  if sys.argv[2]=='True':
   (root/'config/saves/tyravex.msav').write_bytes(b'new world')
   print('[12-30-2026 12:00:00] [I] Saved to config/saves/tyravex.msav.',flush=True)
 elif line.strip()=='exit':
  assert (root/'config/saves/tyravex.msav').read_bytes()==b'new world'
  print('NORMAL_EXIT_AFTER_SAVE',flush=True);break
 elif line.strip()=='abort':break
''')
            runner="from pathlib import Path;from mindustry_supervisor import supervise_mindustry;import sys;raise SystemExit(supervise_mindustry(Path(sys.executable),sys.argv[1:3]+[sys.argv[3]],Path(sys.argv[2]),save_timeout=.2))"
            process=subprocess.Popen([sys.executable,'-c',runner,str(child),temp,str(acknowledge)],stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
            try:
                process.stdin.write(b'exit\n');process.stdin.flush()
                if acknowledge:
                    output=process.communicate(timeout=5)[0]
                    self.assertEqual(process.returncode,0,output)
                    self.assertIn(b'NATIVE_MINDUSTRY_SAVE_CONFIRMED',output)
                    self.assertIn(b'NORMAL_EXIT_AFTER_SAVE',output)
                else:
                    time.sleep(.8);self.assertIsNone(process.poll())
                    process.stdin.write(b'abort\n');process.stdin.flush()
                    output=process.communicate(timeout=5)[0]
                    self.assertIn(b'NATIVE_MINDUSTRY_SAVE_FAILED',output)
                    self.assertNotIn(b'SAVE_CONFIRMED',output)
            finally:
                if process.poll() is None:process.kill();process.communicate()
