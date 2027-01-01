"""Exercise local API and filesystem boundaries without a game process or external network."""
import io,json,os,pathlib,ssl,tempfile,unittest
from pathlib import Path
from unittest.mock import patch,MagicMock

ROOT=Path(__file__).resolve().parents[3]
namespace={'pathlib':pathlib,'os':os}
for path in [ROOT/'nativeruntime/bounded_file.py',ROOT/'steamgames/configuration/unreal_ini.py',ROOT/'steamgames/configuration/satisfactory_api.py',ROOT/'steamgames/configuration/satisfactory.py']:
    exec(path.read_text(),namespace)

class SatisfactoryBoundaries(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory();self.addCleanup(self.temp.cleanup)
        self.root=Path(self.temp.name);self.base=self.root/'project';self.base.mkdir()
        self.values={'SERVER_NAME':'Test Satisfactory','WORLD_NAME':'Tyravex','MAX_PLAYERS':'4','STARTING_LOCATION':'Grass Fields','ADMIN_PASSWORD':'IsolatedAdmin12345','JOIN_PASSWORD':'','TYRAVEX_GAME_HOST_PORT':'32710'}
        self.env=patch.dict(os.environ,self.values);self.env.start();self.addCleanup(self.env.stop)
        self.old_umask=os.umask(0o077);self.addCleanup(lambda:os.umask(self.old_umask))
    def test_valid_defaults_are_bounded(self):
        self.assertEqual(namespace['satisfactory_settings'](self.values),self.values)
    def test_invalid_values_rejected(self):
        for key,value in [('SERVER_NAME','Name '),('SERVER_NAME','-flag'),('SERVER_NAME','x\ny'),('WORLD_NAME','../world'),('WORLD_NAME','Bad World'),('MAX_PLAYERS','5'),('MAX_PLAYERS','0'),('STARTING_LOCATION','unknown'),('ADMIN_PASSWORD',''),('ADMIN_PASSWORD','short'),('JOIN_PASSWORD','bad=secret12345'),('TYRAVEX_GAME_HOST_PORT','65535'),('TYRAVEX_GAME_HOST_PORT','1023')]:
            with self.subTest(key=key,value=value),self.assertRaises(ValueError):
                namespace['satisfactory_settings']({**self.values,key:value})
    def test_join_and_admin_passwords_must_differ(self):
        with self.assertRaises(ValueError):namespace['satisfactory_settings']({**self.values,'JOIN_PASSWORD':self.values['ADMIN_PASSWORD']})
    def test_highest_port_reserves_reliable_tcp(self):
        self.assertEqual(namespace['satisfactory_settings']({**self.values,'TYRAVEX_GAME_HOST_PORT':'65534'})['TYRAVEX_GAME_HOST_PORT'],'65534')
    def test_private_state_is_idempotent(self):
        call=namespace['satisfactory_state'];self.assertEqual(call(self.base),{})
        state={'schemaVersion':1,'token':'e30abcde.'+'a'*64,'stage':'ready','world':'Tyravex'}
        call(self.base,state);self.assertEqual(call(self.base),state)
        self.assertEqual((self.root/'.satisfactory/state.json').stat().st_mode&0o777,0o600)
    def test_state_rejects_malformed_and_unknown_fields_without_rewrite(self):
        folder=self.root/'.satisfactory';folder.mkdir();target=folder/'state.json'
        for raw in [b'[]',b'null',b'{',b'{"schemaVersion":2}',b'{"schemaVersion":1,"token":"bad","stage":"ready"}',b'{"unknown":true}',b'{"schemaVersion":1,"token":"e30abcde.aaaaaaaaaaaaaaaa","stage":"unknown"}']:
            target.write_bytes(raw)
            with self.assertRaises((ValueError,TypeError)):namespace['satisfactory_state'](self.base)
            self.assertEqual(target.read_bytes(),raw)
    def test_state_file_symlink_is_rejected(self):
        folder=self.root/'.satisfactory';folder.mkdir();outside=self.root/'marker';outside.write_bytes(b'owner')
        (folder/'state.json').symlink_to(outside)
        with self.assertRaises(OSError):namespace['satisfactory_state'](self.base)
        self.assertEqual(outside.read_bytes(),b'owner')
    def test_state_directory_symlink_is_rejected(self):
        outside=self.root/'outside';outside.mkdir();(self.root/'.satisfactory').symlink_to(outside,target_is_directory=True)
        with self.assertRaises(OSError):namespace['satisfactory_state'](self.base)
        self.assertEqual(list(outside.iterdir()),[])
    def test_state_fifo_does_not_block(self):
        folder=self.root/'.satisfactory';folder.mkdir();os.mkfifo(folder/'state.json')
        with self.assertRaises(ValueError):namespace['satisfactory_state'](self.base)
    def test_oversized_state_rejected(self):
        folder=self.root/'.satisfactory';folder.mkdir();target=folder/'state.json';target.write_bytes(b' '*131073)
        with self.assertRaises(ValueError):namespace['satisfactory_state'](self.base)
        self.assertEqual(target.stat().st_size,131073)
    def test_certificate_symlink_rejected_before_openssl(self):
        folder=self.base/'FactoryGame/Certificates';folder.mkdir(parents=True);outside=self.root/'marker';outside.write_bytes(b'owner')
        (folder/'cert_chain.pem').symlink_to(outside)
        with patch.object(namespace['subprocess'],'run') as command:
            with self.assertRaises(OSError):namespace['satisfactory_certificate'](self.base)
            command.assert_not_called()
        self.assertEqual(outside.read_bytes(),b'owner')
    def test_partial_certificate_pair_fails_closed(self):
        folder=self.base/'FactoryGame/Certificates';folder.mkdir(parents=True);(folder/'cert_chain.pem').write_bytes(b'certificate')
        with patch.object(namespace['subprocess'],'run') as command:
            with self.assertRaises(ValueError):namespace['satisfactory_certificate'](self.base)
            command.assert_not_called()
    def test_certificate_fifo_rejected_before_openssl(self):
        folder=self.base/'FactoryGame/Certificates';folder.mkdir(parents=True);os.mkfifo(folder/'private_key.pem')
        with patch.object(namespace['subprocess'],'run') as command:
            with self.assertRaises(ValueError):namespace['satisfactory_certificate'](self.base)
            command.assert_not_called()
    def test_owner_ini_is_retained_and_limit_pinned(self):
        call=namespace['_managed_unreal_ini'];folder=self.base/'FactoryGame/Saved/Config/LinuxServer';folder.mkdir(parents=True)
        target=folder/'Game.ini';target.write_text('; owner\n[/Script/Engine.GameSession]\nMaxPlayers=99\n[Owner]\nRule=keep\n')
        call(self.base,['FactoryGame','Saved','Config','LinuxServer'],'Game.ini',lambda _: {'/Script/Engine.GameSession':{'MaxPlayers':'4'}})
        self.assertIn('MaxPlayers=4',target.read_text());self.assertIn('Rule=keep',target.read_text());self.assertIn('; owner',target.read_text())
    def client(self):
        api=namespace['SatisfactoryAPI'].__new__(namespace['SatisfactoryAPI']);api.port=32710;api.token='private-fixture-token';api.context=ssl.create_default_context();return api
    def response(self,status=200,raw=b'{"data":{"health":"healthy"}}'):
        connection=MagicMock();response=connection.getresponse.return_value;response.status=status;response.read.return_value=raw;return connection
    def test_unknown_api_function_rejected(self):
        with patch.object(namespace['http'].client,'HTTPSConnection') as connect:
            with self.assertRaises(namespace['SatisfactoryAPIError']):self.client().call('DeleteSaveFile')
            connect.assert_not_called()
    def test_api_uses_local_https_and_bearer_header(self):
        connection=self.response()
        with patch.object(namespace['http'].client,'HTTPSConnection',return_value=connection) as connect:
            self.assertEqual(self.client().call('HealthCheck',{'clientCustomData':''}),{'health':'healthy'})
            self.assertEqual(connect.call_args.args,('localhost',32710))
            self.assertTrue(connect.call_args.kwargs['context'].check_hostname)
            self.assertEqual(connect.call_args.kwargs['context'].verify_mode,ssl.CERT_REQUIRED)
            headers=connection.request.call_args.args[3];self.assertEqual(headers['Authorization'],'Bearer private-fixture-token')
        connection.close.assert_called_once()
    def test_redirect_is_not_followed(self):
        connection=self.response(302,b'{}')
        with patch.object(namespace['http'].client,'HTTPSConnection',return_value=connection):
            with self.assertRaises(namespace['SatisfactoryAPIError']):self.client().call('HealthCheck')
        self.assertEqual(connection.request.call_count,1)
    def test_oversized_api_reply_rejected(self):
        with patch.object(namespace['http'].client,'HTTPSConnection',return_value=self.response(raw=b'x'*1048577)):
            with self.assertRaises(namespace['SatisfactoryAPIError']):self.client().call('HealthCheck')
    def test_error_payload_never_appears_in_exception_message(self):
        raw=json.dumps({'errorCode':'missing_params','errorMessage':'private-fixture-token'}).encode()
        with patch.object(namespace['http'].client,'HTTPSConnection',return_value=self.response(raw=raw)):
            with self.assertRaises(namespace['SatisfactoryAPIError']) as raised:self.client().call('HealthCheck')
        self.assertEqual(str(raised.exception),'SATISFACTORY_API_UNAVAILABLE')
    def test_non_object_api_reply_rejected(self):
        for raw in [b'[]',b'{"data":[]}',b'{"data":"text"}']:
            with patch.object(namespace['http'].client,'HTTPSConnection',return_value=self.response(raw=raw)):
                with self.assertRaises(namespace['SatisfactoryAPIError']):self.client().call('HealthCheck')
    def test_no_content_success(self):
        with patch.object(namespace['http'].client,'HTTPSConnection',return_value=self.response(204,b'')):
            self.assertEqual(self.client().call('Shutdown'),{})

if __name__=='__main__':unittest.main()
