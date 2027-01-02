"""Exercise Linux boundaries against real immutable runtime metadata and disposable owner trees."""
from pathlib import Path
import importlib.util,json,os,signal,subprocess,sys,tempfile,unittest
sys.path.insert(0,'/tests')
import configuration,install,launch

class ConfigurationTests(unittest.TestCase):
    def test_assigned_port_and_direct_ip_policy(self):
        value=json.loads(configuration.transform(b'{"port":1234,"allowAdmin":true,"password":"owner"}',{},'27964'))
        self.assertEqual(value['port'],27964);self.assertEqual(value['steamQueryPort'],27964)
        self.assertTrue(value['isPrivate']);self.assertTrue(value['requireSteamID'])
        self.assertFalse(value['allowAdmin']);self.assertFalse(value['allowModerator']);self.assertEqual(value['password'],'')
    def test_unicode_name_preserved(self):
        self.assertEqual(json.loads(configuration.transform(b'',{'SERVER_NAME':'Zażółć server'},'27964'))['name'],'Zażółć server')
    def test_owner_fields_cannot_enable_remote_code(self):
        value=json.loads(configuration.transform(b'{"script":"evil","autoRestart":2,"requireSteamID":false}',{},'27964'))
        self.assertNotIn('script',value);self.assertEqual(value['autoRestart'],0);self.assertTrue(value['requireSteamID'])
    def test_invalid_ports(self):
        for port in ['027015','1023','32768','65536','-1','27015;id','27015\n','1e4']:
            with self.subTest(port=port),self.assertRaises(ValueError):configuration.transform(b'',{},port)
    def test_invalid_worlds(self):
        for world in ['../World','a/b','a\\b','.','-world','a'*33,'','a\x00b']:
            with self.subTest(world=world),self.assertRaises(ValueError):configuration.transform(b'',{'WORLD_NAME':world},'27964')
    def test_invalid_player_count(self):
        for count in ['0','17','04','4.0','+4','4\n','four']:
            with self.subTest(count=count),self.assertRaises(ValueError):configuration.transform(b'',{'MAX_PLAYERS':count},'27964')
    def test_invalid_text(self):
        for key,value in [('SERVER_NAME',' '),('SERVER_NAME','x'*65),('DESCRIPTION','x'*257),('DESCRIPTION','x\ny'),('DESCRIPTION','x\x7fy')]:
            with self.subTest(key=key,value=value),self.assertRaises(ValueError):configuration.transform(b'',{key:value},'27964')
    def test_duplicate_json_rejected(self):
        with self.assertRaises(ValueError):configuration.transform(b'{"port":1,"port":2}',{},'27964')
    def test_oversized_json_rejected(self):
        with self.assertRaises(ValueError):configuration.transform(b' '*32769,{},'27964')
    def test_non_object_json_rejected(self):
        for raw in [b'[]',b'null',b'false',b'"text"',b'not-json']:
            with self.subTest(raw=raw),self.assertRaises(ValueError):configuration.transform(raw,{},'27964')

class FilesystemTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.root=Path(self.temp.name);os.environ['TYRAVEX_DISK_MB']='2048'
    def tearDown(self):self.temp.cleanup()
    def test_fresh_install(self):
        install.install(self.root);self.assertEqual((self.root/'project/bin/solace-server').read_bytes(),install.PLACEHOLDER)
        self.assertFalse(os.access(self.root/'project/bin/solace-server',os.X_OK))
    def test_reinstall_retains_owner_world_and_config(self):
        install.install(self.root);project=self.root/'project';(project/'owner.dat').write_bytes(b'owner')
        (project/'Worlds').mkdir();(project/'Worlds/save.dat').write_bytes(b'world')
        (project/'servercfg.dat').write_bytes(b'{"port":1234}')
        install.install(self.root)
        self.assertEqual((project/'Worlds/save.dat').read_bytes(),b'world');self.assertEqual((project/'owner.dat').read_bytes(),b'owner')
        self.assertEqual((project/'servercfg.dat').read_bytes(),b'{"port":1234}')
    def test_foreign_project_is_not_overwritten(self):
        project=self.root/'project';project.mkdir();(project/'owner').write_bytes(b'keep')
        with self.assertRaises((ValueError,OSError)):install.install(self.root)
        self.assertEqual((project/'owner').read_bytes(),b'keep')
    def test_symlink_project_rejected(self):
        target=self.root/'outside';target.mkdir();(self.root/'project').symlink_to(target)
        with self.assertRaises(ValueError):install.install(self.root)
        self.assertEqual(list(target.iterdir()),[])
    def test_linked_marker_rejected(self):
        install.install(self.root);marker=self.root/'project'/install.MARKER;target=self.root/'marker-copy';marker.rename(target);marker.symlink_to(target)
        with self.assertRaises(OSError):install.install(self.root)
    def test_hardlinked_marker_rejected(self):
        install.install(self.root);marker=self.root/'project'/install.MARKER;os.link(marker,self.root/'other')
        with self.assertRaises(ValueError):install.install(self.root)
    def test_fifo_marker_rejected_without_blocking(self):
        project=self.root/'project';project.mkdir();os.mkfifo(project/install.MARKER)
        with self.assertRaises(ValueError):install.install(self.root)
    def test_identity_change_rejected(self):
        install.install(self.root);marker=self.root/'project'/install.MARKER;value=json.loads(marker.read_bytes());value['buildId']='other';marker.write_text(json.dumps(value))
        with self.assertRaises(ValueError):install.install(self.root)
    def test_launcher_parent_link_rejected(self):
        install.install(self.root);binary=self.root/'project/bin/solace-server';binary.unlink();binary.parent.rmdir();outside=self.root/'outside';outside.mkdir();binary.parent.symlink_to(outside)
        with self.assertRaises(OSError):install.install(self.root)
        self.assertEqual(list(outside.iterdir()),[])
    def test_service_disk_minimum(self):
        os.environ['TYRAVEX_DISK_MB']='2047'
        with self.assertRaises(ValueError):install.install(self.root)
    def test_world_tree_rejects_symbolic_link(self):
        root=self.root/'Worlds';root.mkdir();(root/'world').symlink_to(self.root)
        with self.assertRaises(ValueError):launch.checked_world(root)
    def test_world_tree_rejects_hard_link(self):
        root=self.root/'Worlds';root.mkdir();(root/'one').write_bytes(b'save');os.link(root/'one',root/'two')
        with self.assertRaises(ValueError):launch.checked_world(root)
    def test_world_tree_rejects_fifo(self):
        root=self.root/'Worlds';root.mkdir();os.mkfifo(root/'fifo')
        with self.assertRaises(ValueError):launch.checked_world(root)
    def test_world_tree_rejects_oversized_save(self):
        root=self.root/'Worlds';root.mkdir()
        with (root/'save').open('wb') as stream:stream.truncate(768*1024**2+1)
        with self.assertRaises(ValueError):launch.checked_world(root)
    def test_world_tree_accepts_regular_nested_save(self):
        root=self.root/'Worlds';(root/'a').mkdir(parents=True);(root/'a/save').write_bytes(b'owner');launch.checked_world(root)
    def test_private_link_cannot_be_retargeted(self):
        link=self.root/'state';launch.fixed_link(link,self.root/'one');launch.fixed_link(link,self.root/'one')
        with self.assertRaises(ValueError):launch.fixed_link(link,self.root/'two')
    def test_existing_private_directory_is_not_replaced(self):
        path=self.root/'state';path.mkdir()
        with self.assertRaises(ValueError):launch.fixed_link(path,self.root/'one')

class SourceTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        spec=importlib.util.spec_from_file_location('solace_source','/tests/source.py');cls.module=importlib.util.module_from_spec(spec);spec.loader.exec_module(cls.module)
    def test_source_forbids_audio_and_streams(self):
        for name in ['music/theme.ogg','sound/test.wav','x.resource','x.resS','x.mp3','x.bank','foo/StreamingAssets/track.bin']:
            with self.subTest(name=name),self.assertRaises(AssertionError):self.module.safe_path(name)
    def test_source_forbids_traversal_and_absolute_inputs(self):
        for name in ['../engine','/engine','a/../../engine','a\\engine']:
            with self.subTest(name=name),self.assertRaises(AssertionError):self.module.safe_path(name)
    def test_original_code_paths_allowed(self):
        self.module.safe_path('Solace Crafting.x86_64');self.module.safe_path('Solace Crafting_Data/Managed/Assembly-CSharp.dll')
    def test_compiled_identity_has_only_native_non_audio_files(self):
        jobs=json.loads(Path('/tests/depots.json').read_bytes());self.assertEqual(len(jobs),1);self.assertEqual(jobs[0]['manifest'],'4753144436407038694')
        self.assertEqual(len(jobs[0]['files']),1124)
        for row in jobs[0]['files']:self.module.safe_path(row['path'])

if __name__=='__main__':unittest.main(verbosity=2)
