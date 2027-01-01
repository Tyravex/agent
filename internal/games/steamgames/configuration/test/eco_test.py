"""Exercise native JSON files, secret output and actual child signal delivery on Linux."""
import json,os,pathlib,signal,subprocess,sys,tempfile,time,unittest
from pathlib import Path
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3]
namespace={'pathlib':pathlib,'os':os,'sys':sys}
sources=[ROOT/'nativeruntime/bounded_file.py',ROOT/'steamgames/configuration/eco.py',ROOT/'steamgames/configuration/eco_supervisor.py']
for path in sources:exec(path.read_text(),namespace)

class EcoBoundaries(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.root=Path(self.temp.name);self.base=self.root/'project';self.base.mkdir()
  self.values={'SERVER_NAME':'Test Eco','WORLD_NAME':'Game','MAX_PLAYERS':'4','JOIN_PASSWORD':'IsolatedEcoJoin1234','SLG_TOKEN':'','LAN_ONLY':'true','ADVERTISE_ONLINE':'false','TYRAVEX_GAME_HOST_PORT':'32900'}
  self.env=patch.dict(os.environ,self.values);self.env.start();self.addCleanup(self.env.stop)
  previous=os.umask(0o077);self.addCleanup(lambda:os.umask(previous))
 def call(self):namespace['configure_eco']({},self.base)
 def target(self,name):return self.base/'Configs'/(name+'.eco')
 def seed(self,name,raw):self.target(name).parent.mkdir(exist_ok=True);self.target(name).write_bytes(raw)
 def test_offline_is_explicit_and_never_advertised_online(self):
  self.assertEqual(namespace['eco_arguments'](['-nogui'],self.values),['-nogui','-offline'])
  for changes in [{'LAN_ONLY':'false'},{'ADVERTISE_ONLINE':'true'}]:
   with self.assertRaises(ValueError):namespace['eco_settings']({**self.values,**changes})
 def test_online_requires_owner_token_without_offline_fallback(self):
  values={**self.values,'LAN_ONLY':'false','SLG_TOKEN':'SyntheticEcoToken_1234'}
  self.assertEqual(namespace['eco_arguments'](['-nogui'],values),['-nogui','-userToken=SyntheticEcoToken_1234'])
  with self.assertRaises(ValueError):namespace['eco_arguments'](['-nogui'],{**values,'SLG_TOKEN':''})
 def test_invalid_inputs_do_not_rewrite_owner_files(self):
  self.call();before=self.target('Network').read_bytes()
  for key,value in [('SERVER_NAME',''),('SERVER_NAME','Name '),('SERVER_NAME','bad\x1b'),('SERVER_NAME','bad\x81'),('SERVER_NAME','x'*65),('WORLD_NAME','../world'),('WORLD_NAME','Bad World'),('MAX_PLAYERS','33'),('MAX_PLAYERS','0'),('LAN_ONLY','yes'),('SLG_TOKEN','bad token'),('SLG_TOKEN','x'*513),('TYRAVEX_GAME_HOST_PORT','65535'),('TYRAVEX_GAME_HOST_PORT','1023')]:
   with self.subTest(key=key),patch.dict(os.environ,{key:value}),self.assertRaises(Exception):self.call()
   self.assertEqual(self.target('Network').read_bytes(),before)
 def test_network_allocations_and_private_modes_are_reapplied(self):
  self.seed('Network',json.dumps({'OwnerDescription':'keep','GameServerPort':1,'RconServerPort':9999,'RconPassword':'old','PublicServer':True,'UPnPEnabled':True}).encode());self.call()
  value=json.loads(self.target('Network').read_bytes());self.assertEqual(value['OwnerDescription'],'keep')
  self.assertEqual([value[key] for key in ['GameServerPort','WebServerPort','SteamServerPort','RconServerPort']],[32900,32901,0,0]);self.assertEqual(value['RconPassword'],'');self.assertFalse(value['UPnPEnabled']);self.assertFalse(value['PublicServer']);self.assertEqual(value['ReservedSlots'],0)
  with patch.dict(os.environ,{'TYRAVEX_GAME_HOST_PORT':'65534'}):self.call()
  self.assertEqual(json.loads(self.target('Network').read_bytes())['WebServerPort'],65535)
 def test_storage_and_unmanaged_owner_world_configuration_persist(self):
  self.seed('Storage',b'{"SaveName":"Old","StorageDirectory":"../outside","SaveFrequency":120}');self.seed('WorldGenerator',b'{"MapSizePreset":"Small","Owner":"keep"}');before=self.target('WorldGenerator').read_bytes()
  world=self.base/'Storage/Game.db';world.parent.mkdir();world.write_bytes(b'owner-world')
  self.call();storage=json.loads(self.target('Storage').read_bytes());self.assertEqual(storage,{'SaveName':'Game','StorageDirectory':'Storage','SaveFrequency':120});self.assertEqual(world.read_bytes(),b'owner-world');self.assertEqual(before,self.target('WorldGenerator').read_bytes())
  with patch.dict(os.environ,{'WORLD_NAME':'Another'}):self.call()
  self.assertEqual(world.read_bytes(),b'owner-world')
 def test_idempotent_private_files_and_no_token_in_configuration(self):
  self.call();before=self.target('Network').read_bytes();self.call();self.assertEqual(before,self.target('Network').read_bytes());self.assertEqual(self.target('Network').stat().st_mode&0o777,0o600)
  self.assertEqual((self.root/'.dotnet-bundle').stat().st_mode&0o777,0o700)
  with patch.dict(os.environ,{'SLG_TOKEN':'SyntheticEcoToken_1234','LAN_ONLY':'false'}):self.call()
  self.assertNotIn(b'SyntheticEcoToken',self.target('Network').read_bytes())
 def test_ambiguous_malformed_nonfinite_and_nested_json_fail_closed(self):
  for raw in [b'[]',b'null',b'{',b'{"Name":"a","Name":"b"}',b'{"x":NaN}',b'{"x":Infinity}',b'{"x":1e999}',b'{"x":'+b'['*34+b'0'+b']'*34+b'}']:
   with self.subTest(raw=raw):
    self.seed('Network',raw)
    with self.assertRaises(Exception):self.call()
    self.assertEqual(self.target('Network').read_bytes(),raw)
 def test_symlink_fifo_directory_and_oversized_targets_are_rejected(self):
  self.target('Network').parent.mkdir();outside=self.root/'outside';outside.write_bytes(b'keep')
  self.target('Network').symlink_to(outside)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(outside.read_bytes(),b'keep');self.target('Network').unlink();os.mkfifo(self.target('Network'))
  with self.assertRaises(Exception):self.call()
  self.target('Network').unlink();self.target('Network').mkdir()
  with self.assertRaises(Exception):self.call()
  self.target('Network').rmdir();self.target('Network').write_bytes(b'x'*131073)
  with self.assertRaises(Exception):self.call()
 def test_configuration_directory_symlink_is_rejected(self):
  outside=self.root/'outside';outside.mkdir();(self.base/'Configs').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_private_dotnet_directory_cannot_follow_owner_link(self):
  outside=self.root/'outside';outside.mkdir();(self.root/'.dotnet-bundle').symlink_to(outside,target_is_directory=True)
  with self.assertRaises(Exception):self.call()
  self.assertEqual(list(outside.iterdir()),[])
 def test_nul_values_are_rejected_before_an_environment_file_can_be_created(self):
  with self.assertRaises(ValueError):namespace['eco_settings']({**self.values,'JOIN_PASSWORD':'bad'+chr(0)})
 def test_url_encoded_token_is_also_redacted(self):
  values={**self.values,'SLG_TOKEN':'SyntheticEcoToken+1234/='}
  raw=b'SyntheticEcoToken%2B1234%2F%3D SyntheticEcoToken+1234/='
  self.assertEqual(namespace['eco_redacted_line'](raw,values),b'[redacted] [redacted]')
 def test_secret_output_redaction(self):
  values={**self.values,'SLG_TOKEN':'SyntheticEcoToken_1234'}
  self.assertEqual(namespace['eco_redacted_line'](b'SyntheticEcoToken_1234 IsolatedEcoJoin1234\n',values),b'[redacted] [redacted]\n')
 def test_supervisor_forwards_both_normal_stop_signals_as_sigterm_and_redacts_long_lines(self):
  for stop in [signal.SIGINT,signal.SIGTERM]:
   with self.subTest(stop=stop):
    child=self.root/'child.py';receipt=self.root/'saved';ready=self.root/'ready'
    child.write_text("import signal,time,pathlib,sys\n"+f"receipt=pathlib.Path({str(receipt)!r});ready=pathlib.Path({str(ready)!r})\n"+"def stop(number,_frame):\n receipt.write_text(str(number));raise SystemExit(0)\nsignal.signal(signal.SIGTERM,stop)\nprint('IsolatedEcoJoin1234',flush=True)\nprint('x'*65530+'IsolatedEcoJoin1234',flush=True)\nready.write_text('ready')\nwhile True:time.sleep(.05)\n")
    program='\n'.join(path.read_text() for path in sources)+f'\nraise SystemExit(launch_eco(sys.executable,[{str(child)!r}],os.environ))\n'
    launcher=self.root/'launcher.py';launcher.write_text('import sys,pathlib\n'+program)
    output=self.root/'stdout.log'
    with output.open('wb') as stream:
     process=subprocess.Popen([sys.executable,'-B',str(launcher)],stdout=stream,stderr=subprocess.STDOUT)
     try:
      deadline=time.monotonic()+10
      while not ready.exists() and process.poll() is None and time.monotonic()<deadline:time.sleep(.05)
      self.assertTrue(ready.exists());process.send_signal(stop);self.assertEqual(process.wait(timeout=10),0)
     finally:
      if process.poll() is None:process.terminate();process.wait(timeout=10)
    self.assertEqual(receipt.read_text(),str(signal.SIGTERM));raw=output.read_bytes();self.assertNotIn(b'IsolatedEcoJoin1234',raw);self.assertIn(b'[redacted]',raw);self.assertIn(b'size limit',raw);ready.unlink();receipt.unlink()

if __name__=='__main__':unittest.main()
