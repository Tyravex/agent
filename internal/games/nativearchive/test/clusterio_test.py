"""Linux file boundaries and deterministic native wrapper policy; no game or network needed."""
import json,os,pathlib,runpy,sys,tempfile,unittest,zipfile
from unittest import mock
SOURCE=pathlib.Path(__file__).resolve().parents[1]
scope={'__name__':'clusterio_boundary'}
exec((SOURCE/'../nativeruntime/bounded_file.py').read_text()+'\n'+(SOURCE/'clusterio_supervisor.py').read_text(),scope)
guard=scope['_clusterio_existing_world']
class WorldBoundaries(unittest.TestCase):
 def setUp(self):
  self.temp=tempfile.TemporaryDirectory();self.root=pathlib.Path(self.temp.name);self.base=self.root/'project';self.folder=self.base/'instances/Managed Factorio/saves';self.folder.mkdir(parents=True);self.world=self.folder/'world.zip'
 def tearDown(self):self.temp.cleanup()
 def valid(self):
  with zipfile.ZipFile(self.world,'w') as archive:archive.writestr('world/level-init.dat',b'original silent test data'*32)
 def test_existing_world_accepted(self):self.valid();guard(self.base)
 def test_missing_world_rejected(self):
  with self.assertRaises((ValueError,OSError)):guard(self.base)
 def test_short_world_rejected(self):
  self.world.write_bytes(b'PK\x03\x04')
  with self.assertRaises(ValueError):guard(self.base)
 def test_wrong_header_rejected(self):
  self.world.write_bytes(b'x'*1024)
  with self.assertRaises(ValueError):guard(self.base)
 def test_linked_world_rejected(self):
  outside=self.root/'outside';outside.write_bytes(b'preserved');self.world.symlink_to(outside)
  with self.assertRaises((ValueError,OSError)):guard(self.base)
  self.assertEqual(outside.read_bytes(),b'preserved')
 def test_hardlinked_world_rejected(self):
  self.valid();os.link(self.world,self.root/'second')
  with self.assertRaises(ValueError):guard(self.base)
 def test_fifo_rejected_without_blocking(self):
  os.mkfifo(self.world)
  with self.assertRaises(ValueError):guard(self.base)
 def test_sparse_oversized_world_rejected(self):
  with self.world.open('wb') as stream:stream.truncate(4294967297)
  with self.assertRaises(ValueError):guard(self.base)
 def test_linked_parent_rejected(self):
  self.folder.rmdir();self.folder.symlink_to(self.root,target_is_directory=True)
  with self.assertRaises((ValueError,OSError)):guard(self.base)
 def test_partial_initialization_is_not_replayed(self):
  core=self.root/'.native-clusterio';core.mkdir();marker=core/'installation.json';marker.write_text('{"schema":1,"phase":"initializing"}');marker.chmod(0o600)
  values={'SERVER_NAME':'Test','LAN_ONLY':'true'}
  with mock.patch('subprocess.run') as command:
   with self.assertRaisesRegex(ValueError,'CLUSTERIO_INITIALIZATION_REQUIRES_RECOVERY'):scope['supervise_clusterio'](self.base,values,'32980')
   command.assert_not_called()
 def test_linked_initialization_state_rejected(self):
  core=self.root/'.native-clusterio';core.mkdir();target=self.root/'outside';target.write_text('{}');(core/'installation.json').symlink_to(target)
  with self.assertRaises((ValueError,OSError)):scope['supervise_clusterio'](self.base,{'SERVER_NAME':'Test','LAN_ONLY':'true'},'32980')
 def test_unsafe_server_name_never_writes(self):
  with self.assertRaises(ValueError):scope['supervise_clusterio'](self.base,{'SERVER_NAME':'a;quit'},'32980')
  self.assertFalse((self.root/'.native-clusterio').exists())
class SaveProjection(unittest.TestCase):
 setUp=WorldBoundaries.setUp
 tearDown=WorldBoundaries.tearDown
 valid=WorldBoundaries.valid
 # Run only these six independent projection cases; inherited boundaries remain in their original class.
 def private(self):
  core=self.root/'.native-clusterio';(core/'instances/Managed Factorio').mkdir(parents=True);return core,core/'instances/Managed Factorio/saves'
 def test_projection_is_private_to_public_only(self):
  core,link=self.private();scope['_clusterio_saves_projection'](self.base,core,True)
  self.assertTrue(link.is_symlink());self.assertFalse(os.path.isabs(os.readlink(link)));self.assertEqual(link.resolve(),self.folder.resolve());self.assertFalse(list(self.base.rglob('config*.json')))
 def test_nonempty_private_saves_never_deleted(self):
  core,link=self.private();link.mkdir();old=link/'old.zip';old.write_bytes(b'preserved')
  with self.assertRaises(ValueError):scope['_clusterio_saves_projection'](self.base,core,True)
  self.assertEqual(old.read_bytes(),b'preserved')
 def test_missing_projection_requires_recovery(self):
  core,_link=self.private()
  with self.assertRaises(ValueError):scope['_clusterio_saves_projection'](self.base,core)
 def test_foreign_projection_requires_recovery(self):
  core,link=self.private();link.symlink_to('/tmp',target_is_directory=True)
  with self.assertRaises(ValueError):scope['_clusterio_saves_projection'](self.base,core)
  self.assertEqual(os.readlink(link),'/tmp')
 def test_linked_public_parent_rejected(self):
  core,_link=self.private();self.folder.rmdir();self.folder.parent.rmdir();outside=self.root/'outside';outside.mkdir();self.folder.parent.symlink_to(outside,target_is_directory=True)
  with self.assertRaises(OSError):scope['_clusterio_saves_projection'](self.base,core,True)
  self.assertFalse(any(outside.iterdir()))
 def test_projection_restart_preserves_world(self):
  core,_link=self.private();self.valid();old=self.world.read_bytes();scope['_clusterio_saves_projection'](self.base,core,True);scope['_clusterio_saves_projection'](self.base,core)
  self.assertEqual(self.world.read_bytes(),old);guard(self.base)

class WrapperPolicy(unittest.TestCase):
 def run_wrapper(self,args,port='32980'):
  with mock.patch.dict(os.environ,{'TYRAVEX_GAME_HOST_PORT':port}),mock.patch.object(sys,'argv',['factorio',*args]),mock.patch('os.execv') as execute:
   runpy.run_path(str(SOURCE/'runtime/clusterio/factorio_wrapper.py'),run_name='wrapper_test');return execute.call_args.args
 def test_rcon_is_loopback_and_gameport_is_managed(self):
  binary,args=self.run_wrapper(['--start-server','world.zip','--port','32980','--rcon-port','32982','--bind','8.8.8.8','--rcon-bind','0.0.0.0:1234'])
  self.assertTrue(binary.endswith('/factorio-native'));self.assertNotIn('--rcon-port',args);self.assertNotIn('8.8.8.8',args);self.assertEqual(args[args.index('--rcon-bind')+1],'127.0.0.1:32982');self.assertEqual(args[args.index('--bind')+1],'0.0.0.0')
 def test_port_override_rejected(self):
  with self.assertRaises(SystemExit):self.run_wrapper(['--start-server','world.zip','--port','1234'])
 def test_missing_managed_port_rejected(self):
  with self.assertRaises(SystemExit):self.run_wrapper(['--start-server','world.zip'])
 def test_duplicate_port_rejected(self):
  with self.assertRaises(SystemExit):self.run_wrapper(['--port','32980','--port','32980'])
 def test_unassigned_environment_port_rejected(self):
  with self.assertRaises(SystemExit):self.run_wrapper(['--version'],port='65535')
 def test_unsafe_rcon_argument_rejected(self):
  with self.assertRaises(SystemExit):self.run_wrapper(['--port','32980','--rcon-port','abc'])
