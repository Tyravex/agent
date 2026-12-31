"""Configuration regressions independent of a game process or Docker."""
from pathlib import Path
import importlib.util
import json
import tempfile
import unittest

spec=importlib.util.spec_from_file_location('openmp_config',Path(__file__).with_name('openmp.py'))
module=importlib.util.module_from_spec(spec);spec.loader.exec_module(module)

class OpenMPConfiguration(unittest.TestCase):
    def configure(self, previous=b'{}', **values):
        captured={}
        def managed(directory, parents, name, transform):
            self.assertEqual((parents,name),([], 'config.json'))
            captured['bytes']=transform(previous)
        module._managed_file=managed
        with tempfile.TemporaryDirectory() as root:
            module.configure_openmp(Path(root),dict(SERVER_NAME='Tyravex open.mp',MAX_PLAYERS='20',LAN_ONLY='true',**values),'32174')
        return captured['bytes']

    def test_owner_gameplay_and_scripts_survive_allocation_refresh(self):
        raw=json.dumps({'network':{'port':1,'bind':'127.0.0.1','stream_radius':150},'pawn':{'main_scripts':['derby 1']},'game':{'weather':7},'language':'English','artwork':{'enable':True},'rcon':{'enable':True},'logging':{'file':'old.log'}}).encode()
        result=json.loads(self.configure(raw))
        self.assertEqual(result['network']['port'],32174)
        self.assertEqual(result['network']['bind'],'0.0.0.0')
        self.assertEqual(result['network']['stream_radius'],150)
        self.assertEqual(result['pawn']['main_scripts'],['derby 1'])
        self.assertEqual(result['game']['weather'],7)
        self.assertFalse(result['artwork']['enable'])
        self.assertFalse(result['rcon']['enable'])
        self.assertFalse(result['announce'])
        self.assertTrue(result['enable_query'])
        self.assertEqual(self.configure(self.configure(raw)),self.configure(raw))

    def test_malformed_and_ambiguous_json_is_not_accepted(self):
        for raw in [b'[]',b'null',b'{"network":1}',b'{"network":{},"network":{}}',b'{"network.port":1}',b'{"x":NaN}',b'{"x":Infinity}',b'\xff']:
            with self.subTest(raw=raw),self.assertRaises((ValueError,UnicodeError)):
                self.configure(raw)

    def test_legacy_config_is_rejected_before_rewrite(self):
        with tempfile.TemporaryDirectory() as root:
            root=Path(root);(root/'server.cfg').write_text('port 1')
            module._managed_file=lambda *_args:self.fail('legacy source must not trigger a write')
            with self.assertRaisesRegex(ValueError,'LEGACY_CONFIGURATION_UNSUPPORTED'):
                module.configure_openmp(root,{'SERVER_NAME':'Test','MAX_PLAYERS':'20','LAN_ONLY':'true'},'32174')

if __name__=='__main__':unittest.main()
