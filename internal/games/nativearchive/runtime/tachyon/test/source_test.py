import copy,json,unittest
from pathlib import Path
from source import validate_identity,NoRedirect

IDENTITY=json.loads((Path(__file__).resolve().parents[1]/'identity.json').read_bytes())
class SourceTests(unittest.TestCase):
    def test_positive_inventory_is_complete(self):
        self.assertEqual(len(validate_identity(IDENTITY)),503)
    def test_parent_traversal_is_rejected(self):
        value=copy.deepcopy(IDENTITY);value['files'][0]['path']='../escape.cfg'
        with self.assertRaises(ValueError):validate_identity(value)
    def test_media_directory_is_rejected(self):
        value=copy.deepcopy(IDENTITY);value['files'][0]['path']='music/track.txt'
        with self.assertRaises(ValueError):validate_identity(value)
    def test_unreviewed_extension_is_rejected(self):
        value=copy.deepcopy(IDENTITY);value['files'][0]['path']='unsafe.sh'
        with self.assertRaises(ValueError):validate_identity(value)
    def test_duplicate_path_is_rejected(self):
        value=copy.deepcopy(IDENTITY);value['files'][0]['path']=value['files'][1]['path']
        with self.assertRaises(ValueError):validate_identity(value)
    def test_changed_jar_identity_is_rejected(self):
        value=copy.deepcopy(IDENTITY);next(row for row in value['files'] if row['path'].endswith('.jar'))['sha256']='0'*64
        with self.assertRaises(ValueError):validate_identity(value)
    def test_source_commit_cannot_drift(self):
        value=copy.deepcopy(IDENTITY);value['sourceCommit']='0'*40
        with self.assertRaises(ValueError):validate_identity(value)
    def test_redirect_is_rejected(self):
        with self.assertRaises(ValueError):NoRedirect().redirect_request(None,None,None,None,None,'http://127.0.0.1/')
