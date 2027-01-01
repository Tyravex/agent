"""Exercise real descriptor and configuration boundaries on an isolated Linux filesystem."""
import copy
import tempfile
import unittest

class AssettoBoundaryTests(unittest.TestCase):
    def setUp(self):
        self.tmp=tempfile.TemporaryDirectory();self.root=Path(self.tmp.name);self.base=self.root/'project';self.base.mkdir()
        self.values={'SERVER_NAME':'Tyravex Assetto Fixture','MAX_PLAYERS':'2','ASSETTO_MODE':'FREEROAM','TRACK_NAME':'fixture','TRACK_LAYOUT':'','JOIN_PASSWORD':'','REGISTER_TO_LOBBY':'false'}
        files={'cfg/server_cfg.ini':'[SERVER]\nudp_port=1234\nTCP_PORT=1234\nHTTP_PORT=1235\nADMIN_PASSWORD=OwnerMustNotBecomeAdminPassword\n[PRACTICE]\nINFINITE=1\n',
               'cfg/entry_list.ini':'[CAR_0]\nMODEL=fixture\nSKIN=fixture\nAI=auto\n[CAR_1]\nMODEL=fixture\nSKIN=fixture\nAI=none\n',
               'cfg/extra.json':'{"ServerDescription":"Original fixture","AiParams":{"TrafficDensity":0.5}}',
               'cfg/data_track_params.ini':'[fixture]\nNAME=Original fixture\nLATITUDE=0\nLONGITUDE=0\nTIMEZONE=UTC\n',
               'content/cars/fixture/data.acd':'Original opaque fixture, not a game asset.',
               'content/tracks/fixture/data/surfaces.ini':'[SURFACE_0]\nKEY=ROAD\nFRICTION=1\n',
               'content/tracks/fixture/ai/fast_lane.ai':'Original bounded presence fixture. Native format is tested separately.'}
        for path,raw in files.items():
            target=self.base/path;target.parent.mkdir(parents=True,exist_ok=True);target.write_text(raw)
        (self.base/'content/tracks/fixture/ai/fast_lane.ai').write_bytes(struct.pack('<ii',-1,2)+struct.pack('<fffff',0,0,0,100,1)+struct.pack('<fffff',1,0,0,100,1))
    def tearDown(self):self.tmp.cleanup()
    def configure(self):return configure_assetto(self.base,self.values,'33170')
    def reject(self):
        with self.assertRaises((ValueError,OSError)):self.configure()
    def test_managed_network_and_steam_policy(self):
        public=(self.base/'cfg/server_cfg.ini').read_bytes();args=self.configure();private=self.root/'.native-assetto/cfg'
        self.assertEqual(args,['-c',str(private/'server_cfg.ini'),'-e',str(private/'entry_list.ini')])
        cfg=assetto_ini((private/'server_cfg.ini').read_bytes());extra=json.loads((private/'extra_cfg.yml').read_bytes())
        for key,value in [('UDP_PORT','33170'),('TCP_PORT','33170'),('HTTP_PORT','33171'),('UDP_PLUGIN_LOCAL_PORT','0'),('UDP_PLUGIN_ADDRESS','')]:self.assertEqual(cfg['SERVER'][key],value)
        self.assertNotIn('udp_port',cfg['SERVER']);self.assertTrue(extra['UseSteamAuth']);self.assertFalse(extra['EnableACProSupport']);self.assertFalse(extra['EnableUPnP']);self.assertEqual(extra['RconPort'],0);self.assertEqual(extra['EnablePlugins'],[])
        self.assertNotEqual(cfg['SERVER']['ADMIN_PASSWORD'],'OwnerMustNotBecomeAdminPassword');self.assertEqual((self.base/'cfg/server_cfg.ini').read_bytes(),public)
        self.assertEqual((private/'server_cfg.ini').stat().st_mode&0o077,0)
        self.assertNotIn(cfg['SERVER']['ADMIN_PASSWORD'],(self.base/'cfg/server_cfg.ini').read_text())
    def test_admin_identity_survives_restart(self):
        self.configure();key=(self.root/'.native-assetto/admin.key').read_bytes();self.configure();self.assertEqual((self.root/'.native-assetto/admin.key').read_bytes(),key)
    def test_freeroam_forces_ai_off(self):
        self.configure();extra=json.loads((self.root/'.native-assetto/cfg/extra_cfg.yml').read_bytes());entries=assetto_ini((self.root/'.native-assetto/cfg/entry_list.ini').read_bytes())
        self.assertFalse(extra['EnableAi']);self.assertTrue(all(row['AI']=='none' for row in entries.values() if 'AI' in row))
    def test_ai_keeps_owner_slots_and_bounded_density(self):
        self.values['ASSETTO_MODE']='AI';self.configure();extra=json.loads((self.root/'.native-assetto/cfg/extra_cfg.yml').read_bytes());self.assertTrue(extra['EnableAi']);self.assertEqual(extra['AiParams']['TrafficDensity'],0.5);self.assertEqual(extra['AiParams']['MaxPlayerCount'],1)
    def test_ai_requires_a_lane(self):
        self.values['ASSETTO_MODE']='AI';(self.base/'content/tracks/fixture/ai/fast_lane.ai').unlink();self.reject()
    def test_ai_requires_ai_slots(self):
        self.values['ASSETTO_MODE']='AI';p=self.base/'cfg/entry_list.ini';p.write_text(p.read_text().replace('AI=auto','AI=none'));self.reject()
    def test_missing_car_data_is_not_fake_readiness(self):
        (self.base/'content/cars/fixture/data.acd').unlink();self.reject()
    def test_no_arbitrary_extra_options(self):
        for value in [{'UseSteamAuth':False},{'RconPort':1234},{'EnablePlugins':['owner']},{'LokiSettings':{'Url':'http://example.invalid'}}]:
            (self.base/'cfg/extra.json').write_text(json.dumps(value));self.reject()
    def test_invalid_ai_parameters(self):
        for value in [{'TrafficDensity':999},{'MaxSpeedKph':True},{'LaneWidthMeters':0},{'TwoWayTraffic':'true'},{'TrafficDensity':float('nan')}]:
            (self.base/'cfg/extra.json').write_text(json.dumps({'AiParams':value}));self.reject()
    def test_unknown_track_is_not_fetched(self):
        self.values['TRACK_NAME']='other';self.reject()
    def test_model_path_escape(self):
        p=self.base/'cfg/entry_list.ini';p.write_text(p.read_text().replace('MODEL=fixture','MODEL=../outside'));self.reject()
    def test_symlink_config(self):
        p=self.base/'cfg/server_cfg.ini';p.unlink();p.symlink_to(self.base/'cfg/entry_list.ini');self.reject()
    def test_symlink_car_directory(self):
        p=self.base/'content/cars/fixture';(p/'data.acd').unlink();p.rmdir();p.symlink_to(self.base/'cfg',target_is_directory=True);self.reject()
    def test_hardlinked_config(self):
        p=self.base/'cfg/server_cfg.ini';os.link(p,self.root/'alias');self.reject()
    def test_fifo_config_does_not_block(self):
        p=self.base/'cfg/server_cfg.ini';p.unlink();os.mkfifo(p);self.reject()
    def test_oversized_config(self):
        (self.base/'cfg/server_cfg.ini').write_bytes(b'x'*131073);self.reject()
    def test_multiline_ini_value(self):
        (self.base/'cfg/server_cfg.ini').write_text('[SERVER]\nNAME=foo\n  TCP_PORT=1234\n');self.reject()
    def test_case_alias_collision(self):
        (self.base/'cfg/server_cfg.ini').write_text('[SERVER]\nTCP_PORT=1234\ntcp_port=1235\n');self.reject()
    def test_configuration_values(self):
        for key,value in [('TRACK_NAME','../outside'),('TRACK_LAYOUT','x/y'),('SERVER_NAME','x\nPORT=1234'),('JOIN_PASSWORD','x";quit'),('ASSETTO_MODE','OTHER'),('MAX_PLAYERS','65')]:
            previous=self.values.copy();self.values[key]=value;self.reject();self.values=previous
    def test_layout_requires_its_own_track_data(self):
        self.values['TRACK_LAYOUT']='layout';self.reject()
    def test_lane_count_is_bounded_before_native_allocation(self):
        with self.assertRaises(ValueError):assetto_lane(struct.pack('<ii',-1,2147483647))
    def test_truncated_lane(self):
        with self.assertRaises(ValueError):assetto_lane(struct.pack('<ii',-1,2))
    def test_unknown_lane_version(self):
        with self.assertRaises(ValueError):assetto_lane(struct.pack('<ii',99,2)+b'x'*40)
    def test_lane_package_path(self):
        stream=io.BytesIO()
        with zipfile.ZipFile(stream,'w') as archive:archive.writestr('../outside.ai',b'x')
        with self.assertRaises(ValueError):assetto_lane_package(stream.getvalue())
    def test_lane_package_requires_lane(self):
        stream=io.BytesIO()
        with zipfile.ZipFile(stream,'w') as archive:archive.writestr('config.yml','Author: Original fixture')
        with self.assertRaises(ValueError):assetto_lane_package(stream.getvalue())

suite=unittest.defaultTestLoader.loadTestsFromTestCase(AssettoBoundaryTests)
result=unittest.TextTestRunner(verbosity=1).run(suite)
if not result.wasSuccessful():raise SystemExit(1)
print('ASSETTO_CONFIGURATION_BOUNDARY_PASS',result.testsRun,flush=True)
