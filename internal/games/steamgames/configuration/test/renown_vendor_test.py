"""Use synthetic credentials in negative cases and do not print real Steam integration values."""
from pathlib import Path
import json,unittest
import os,tempfile,contextlib,io
from unittest.mock import patch
ROOT=Path(__file__).resolve().parents[3];namespace={}
exec((ROOT/'nativeruntime/bounded_file.py').read_text(),namespace)
exec((ROOT/'steamgames/configuration/renown_vendor.py').read_text(),namespace)
renown_vendor_fields=namespace['renown_vendor_fields'];steam_application=namespace['steam_application']


def quote(value):
    return '"'+value.replace('\\','\\\\').replace('"','\\"')+'"'

def vdf(value):
    return '{\n'+''.join(quote(str(key))+'\n'+(vdf(item) if isinstance(item,dict) else quote(str(item)))+'\n' for key,item in value.items())+'}\n'

def metadata(arguments=None):
    arguments=arguments or '-stat -log -newconsole -ini:Engine:[EpicOnlineServices]:DedicatedServerClientId=SyntheticClient123456 -ini:Engine:[EpicOnlineServices]:DedicatedServerClientSecret=SyntheticSecret123456'
    return {'config':{'launch':{'0':{'executable':'Renown_CombatServer.exe','config':{'oslist':'windows'},'arguments':'ignored'},
                                '1':{'executable':'Renown_CombatServer.sh','config':{'oslist':'linux'},'arguments':arguments}}}}

def raw(value):
    return ('Steam output prefix\n"1512690"\n'+vdf(value)+'Steam output suffix\n').encode()

class VendorMetadata(unittest.TestCase):
    def test_selects_only_reviewed_linux_launch(self):
        result=renown_vendor_fields(raw(metadata()))
        self.assertEqual(set(result),{'DedicatedServerClientId','DedicatedServerClientSecret'})
    def test_ignores_windows_launch_values(self):
        data=metadata();data['config']['launch']['0']['arguments']='secret Windows arguments'
        self.assertEqual(renown_vendor_fields(raw(data))['DedicatedServerClientId'],'SyntheticClient123456')
    def test_rejects_missing_or_ambiguous_linux_launch(self):
        data=metadata();del data['config']['launch']['1']
        with self.assertRaises(ValueError):renown_vendor_fields(raw(data))
        data=metadata();data['config']['launch']['2']=data['config']['launch']['1']
        with self.assertRaises(ValueError):renown_vendor_fields(raw(data))
    def test_rejects_other_executable_or_application(self):
        data=metadata();data['config']['launch']['1']['executable']='sh -c evil'
        with self.assertRaises(ValueError):renown_vendor_fields(raw(data))
        with self.assertRaises(ValueError):renown_vendor_fields(raw(metadata()).replace(b'1512690',b'629800'))
    def test_rejects_arbitrary_launch_flags_and_duplicate_fields(self):
        base=metadata()['config']['launch']['1']['arguments']
        for extra in [' -ExecCmds=quit',' -ini:Engine:[EpicOnlineServices]:DedicatedServerClientId=SyntheticDuplicate123456',' -AUTH_PASSWORD=arbitrary']:
            with self.assertRaises(ValueError):renown_vendor_fields(raw(metadata(base+extra)))
    def test_rejects_control_values_and_bounded_input(self):
        base=metadata()['config']['launch']['1']['arguments']
        for content in [raw(metadata(base.replace('SyntheticSecret123456','invalid'))),b'x'*1048577,b'\x00',b'\xff',b'"1512690"\n{"a" "b" "A" "c"}',b'"1512690"\n{"a" {']:
            with self.assertRaises(ValueError):renown_vendor_fields(content)

class VendorStorage(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup);self.base=Path(self.temp.name)
        previous=os.umask(0o022);self.addCleanup(lambda:os.umask(previous))
        self.source=self.base/'metadata';self.source.write_bytes(raw(metadata()))
        self.target=self.base/'.tyravex-renown/vendor-auth.json'
    def test_private_atomic_storage_and_non_disclosing_load(self):
        output=io.StringIO()
        with contextlib.redirect_stdout(output):
            namespace['setup_renown_vendor'](self.source,self.base)
            result=namespace['load_renown_vendor'](self.base)
        self.assertEqual(set(result),{'DedicatedServerClientId','DedicatedServerClientSecret'})
        self.assertEqual(self.target.stat().st_mode&0o777,0o600);self.assertEqual(output.getvalue(),'')
    def test_symlink_fifo_and_oversized_input_are_rejected(self):
        outside=self.base/'outside';outside.write_bytes(raw(metadata()));self.source.unlink();self.source.symlink_to(outside)
        with self.assertRaises(Exception):namespace['setup_renown_vendor'](self.source,self.base)
        self.source.unlink();os.mkfifo(self.source)
        with self.assertRaises(Exception):namespace['setup_renown_vendor'](self.source,self.base)
        self.source.unlink();self.source.write_bytes(b'x'*1048577)
        with self.assertRaises(Exception):namespace['setup_renown_vendor'](self.source,self.base)
        self.assertFalse(self.target.exists())
    def test_missing_fields_duplicate_keys_and_invalid_values_fail_closed(self):
        self.target.parent.mkdir()
        for value in ['{}','{"DedicatedServerClientId":"SyntheticClient123456","DedicatedServerClientId":"duplicate"}','[]','{"DedicatedServerClientId":"SyntheticClient123456","DedicatedServerClientSecret":"bad"}']:
            self.target.write_text(value)
            with self.assertRaises(ValueError):namespace['load_renown_vendor'](self.base)
            self.assertEqual(self.target.read_text(),value)
    def test_output_path_symlink_is_rejected_without_touching_target(self):
        self.target.parent.mkdir();outside=self.base/'outside';outside.write_text('untouched');self.target.symlink_to(outside)
        with self.assertRaises(Exception):namespace['setup_renown_vendor'](self.source,self.base)
        self.assertEqual(outside.read_text(),'untouched')

if __name__=='__main__':unittest.main()
