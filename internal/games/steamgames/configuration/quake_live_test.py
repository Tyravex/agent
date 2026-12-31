"""Exercise the actual bounded cvar reconciliation, not a mirrored implementation."""
import os,stat,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
namespace={};root=Path(__file__).resolve().parents[2]
exec((root/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('quake-live.py').read_text(encoding='utf-8'),namespace)
class QuakeLiveConfiguration(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);(self.root/'baseq3').mkdir();self.target=self.root/'baseq3/server.cfg'
    def configure(self,**changes):
        values=dict(TYRAVEX_GAME_HOST_PORT='32406',STARTUP_MAP='campgrounds',FACTORY='ffa',MAX_PLAYERS='16',SERVER_TYPE='1');values.update(changes)
        with patch.dict(os.environ,values):namespace['configure_quake_live']({},self.root)
    def test_owner_fields_survive_managed_cvars_are_authoritative_and_idempotent(self):
        self.target.write_bytes(b'// owner\nset sv_hostname "Owner arena"\nset g_password "owner-secret"\nset NET_PORT "1"\nset serverstartup "map bloodrun duel"\nset zmq_rcon_enable "1"\n')
        self.configure();raw=self.target.read_bytes()
        for item in [b'Owner arena',b'owner-secret',b'net_port "32406"',b'serverstartup "map campgrounds ffa"',b'zmq_rcon_enable "0"',b'zmq_stats_enable "0"']:self.assertIn(item,raw)
        self.assertNotIn(b'NET_PORT',raw);self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        self.configure();self.assertEqual(raw,self.target.read_bytes())
        self.configure(FACTORY='duel');self.assertIn(b'map campgrounds duel',self.target.read_bytes())
    def test_executable_or_ambiguous_config_is_rejected_unchanged(self):
        for raw in [b'\xff',b'x'*131073,b'exec other.cfg',b'set net_port "1";quit',b'alias startup quit',b'set foo "unterminated',b'set foo "line\rbreak"',b'set foo "line\xe2\x80\xa8break"',b'set foo "escaped\\"']:
            self.target.write_bytes(raw)
            with self.subTest(raw=raw[:50]),self.assertRaises((ValueError,UnicodeError,OSError)):self.configure()
            self.assertEqual(raw,self.target.read_bytes())
    def test_unreviewed_values_cannot_become_programs_or_ports(self):
        for changes in [dict(FACTORY='ffa;quit'),dict(STARTUP_MAP='../map'),dict(MAX_PLAYERS='33'),dict(SERVER_TYPE='0'),dict(TYRAVEX_GAME_HOST_PORT='1')]:
            with self.assertRaises(ValueError):self.configure(**changes)
            self.assertFalse(self.target.exists())
    def test_links_and_fifos_do_not_escape_or_block(self):
        outside=self.root/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((ValueError,OSError)):self.configure()
if __name__=='__main__':unittest.main()
