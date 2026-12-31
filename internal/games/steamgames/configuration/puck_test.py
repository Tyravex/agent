"""Exercise the actual bounded stock-server JSON transform on Linux."""
import json,os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
namespace={}
root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('puck.py').read_text(encoding='utf-8'),namespace)
class PuckConfiguration(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);self.base=self.root/'project';self.base.mkdir();self.target=self.base/'server_config.json'
    def configure(self,**changes):
        values=dict(SERVER_NAME='Tyravex Puck',TYRAVEX_GAME_HOST_PORT='32492',MAX_PLAYERS='12',PUBLIC='false');values.update(changes)
        with patch.dict(os.environ,values):namespace['configure_puck']({},self.base)
    def test_owner_rules_survive_and_managed_fields_are_reapplied(self):
        self.target.write_text(json.dumps(dict(port=1,name='owner',maxPlayers=99,password='owner-secret',tickRate=80,approvalTimeout=12,useVoip=True,mods=[dict(id='unreviewed')],gameMode='unsupported',level='other',isPublic=True)))
        self.configure();data=json.loads(self.target.read_bytes());self.assertEqual(data['port'],32492);self.assertEqual(data['maxPlayers'],12);self.assertEqual(data['tickRate'],80);self.assertEqual(data['approvalTimeout'],12);self.assertIsNone(data['password']);self.assertFalse(data['isPublic']);self.assertFalse(data['useVoip']);self.assertEqual(data['mods'],[]);self.assertEqual(data['gameMode'],'public');self.assertEqual(data['level'],'default');self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        library=self.root/'.puck-no-music';self.assertEqual([x.name for x in library.iterdir()],['.tyravex']);self.configure();self.assertEqual(data,json.loads(self.target.read_bytes()))
    def test_malformed_duplicate_and_oversized_json_is_not_replaced(self):
        for raw in [b'\xff',b'x'*131073,b'[]',b'null',b'{"port":1,"port":2}',b'{"port":1,"PORT":2}',b'{"tickRate":NaN}',b'{"tickRate":Infinity}']:
            self.target.write_bytes(raw)
            with self.subTest(raw=raw[:50]),self.assertRaises((ValueError,UnicodeError,OSError)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)
    def test_links_fifos_and_empty_library_links_are_rejected(self):
        outside=self.root/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.target.unlink();(self.root/'.puck-no-music').symlink_to(self.base,target_is_directory=True)
        with self.assertRaises((ValueError,OSError)):self.configure()
    def test_invalid_names_allocation_and_limits_are_rejected(self):
        for values in [dict(SERVER_NAME=' '),dict(SERVER_NAME='x\x1by'),dict(SERVER_NAME='x\u2028y'),dict(SERVER_NAME='x'*65),dict(TYRAVEX_GAME_HOST_PORT='1'),dict(MAX_PLAYERS='13'),dict(MAX_PLAYERS='0'),dict(PUBLIC='yes')]:
            with self.subTest(values=values),self.assertRaises(ValueError):self.configure(**values)
if __name__=='__main__':unittest.main()
