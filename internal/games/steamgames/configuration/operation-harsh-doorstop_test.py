"""Exercise the OHD Unreal argument boundary on Linux without launching a game."""
import os,tempfile,unittest
from pathlib import Path
from unittest.mock import patch
namespace={'os':os};exec(Path(__file__).with_name('operation-harsh-doorstop.py').read_text(),namespace)
class OHDConfiguration(unittest.TestCase):
 def configure(self,base,**values):
  environment=dict(SERVER_NAME='Tyravex OHD',MAX_PLAYERS='8',TYRAVEX_GAME_HOST_PORT='32520');environment.update(values)
  with patch.dict(os.environ,environment):namespace['configure_ohd']({},base)
 def test_quoted_engine_names_cannot_escape_into_flags(self):
  for name in ['',' ','x" -EnableRCON','x\\tail','x\nnext','x\x1bnext','x\u2028next','x'*65]:
   with self.subTest(name=name),self.assertRaises(ValueError):self.configure(Path('/unused'),SERVER_NAME=name)
  self.configure(Path('/unused'),SERVER_NAME='Tyravex OHD (test)')
 def test_ports_slots_and_owner_data(self):
  for values in [dict(MAX_PLAYERS='9'),dict(MAX_PLAYERS='0'),dict(MAX_PLAYERS='٨'),dict(TYRAVEX_GAME_HOST_PORT='65535'),dict(TYRAVEX_GAME_HOST_PORT='1')]:
   with self.subTest(values=values),self.assertRaises(ValueError):self.configure(Path('/unused'),**values)
  with tempfile.TemporaryDirectory() as directory:
   base=Path(directory);target=base/'Engine.ini';original=b'[Core.System]\nPaths=one\nPaths=two\n';target.write_bytes(original);self.configure(base);self.assertEqual(target.read_bytes(),original)
if __name__=='__main__':unittest.main()
