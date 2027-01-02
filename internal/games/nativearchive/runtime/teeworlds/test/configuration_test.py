"""Allocation, scalar parsing and secret isolation are independent of game startup."""
import unittest
from configuration import settings,transform_owner,private_configuration,parse_owner,quote

class ConfigurationTests(unittest.TestCase):
    def setUp(self):self.values={'SERVER_NAME':'Tyravex Test','MAX_PLAYERS':'8','GAME_MODE':'dm','MAP_NAME':'auto','JOIN_PASSWORD':''}
    def test_default_and_boundary_allocations(self):
        for port in ['1024','37940','65535']:
            with self.subTest(port=port):self.assertEqual(settings(self.values,port)['sv_port'],port)
    def test_invalid_or_injected_ports_reject(self):
        for port in ['0','1023','65536','08303','8303;exec secret','8303\n',' 8303','+8303','8.3e3']:
            with self.subTest(port=port),self.assertRaises(ValueError):settings(self.values,port)
    def test_all_stock_modes_share_one_contract(self):
        for mode in ['dm','tdm','ctf','lms','lts']:
            result=settings(dict(self.values,GAME_MODE=mode),'8303')
            self.assertEqual(result['sv_map'],'ctf1' if mode=='ctf' else 'dm1')
    def test_ctf_requires_a_flag_map(self):
        with self.assertRaises(ValueError):settings(dict(self.values,GAME_MODE='ctf',MAP_NAME='dm1'),'8303')
    def test_only_reviewed_maps_and_modes_are_allowed(self):
        for key,value in [('GAME_MODE','custom'),('MAP_NAME','../secret'),('MAP_NAME','owner-map')]:
            with self.subTest(key=key),self.assertRaises(ValueError):settings(dict(self.values,**{key:value}),'8303')
    def test_capacity_is_canonical_and_bounded(self):
        for value in ['1','16']:self.assertEqual(settings(dict(self.values,MAX_PLAYERS=value),'8303')['sv_player_slots'],value)
        for value in ['0','17','08','-1','1;shutdown']:
            with self.subTest(value=value),self.assertRaises(ValueError):settings(dict(self.values,MAX_PLAYERS=value),'8303')
    def test_name_and_join_password_cannot_inject_commands(self):
        for key,value in [('SERVER_NAME','bad";shutdown'),('SERVER_NAME','X'*65),('SERVER_NAME',' X'),('JOIN_PASSWORD','short'),('JOIN_PASSWORD','x'*32),('JOIN_PASSWORD','x'*12+'\n')]:
            with self.subTest(key=key,value=value),self.assertRaises(ValueError):settings(dict(self.values,**{key:value}),'8303')
    def test_optional_private_join_password(self):
        self.assertEqual(settings(self.values,'8303')['password'],'')
        self.assertEqual(settings(dict(self.values,JOIN_PASSWORD='x'*12),'8303')['password'],'x'*12)
    def test_owner_gameplay_preferences_remain(self):
        raw=b'# retained\nsv_motd "Hello world"\nsv_scorelimit 20\n'
        updated=transform_owner(raw,self.values,'37940')
        self.assertIn(b'# retained',updated);self.assertEqual(parse_owner(updated)[1],{'sv_motd':'Hello world','sv_scorelimit':'20'})
    def test_managed_owner_values_are_replaced_without_copying_internal_secrets(self):
        updated=transform_owner(b'sv_port 1234\nec_password old_secret\nsv_rcon_password old_secret\n',self.values,'37940')
        self.assertIn(b'sv_port "37940"',updated);self.assertNotIn(b'old_secret',updated)
        self.assertNotIn(b'ec_password',updated);self.assertNotIn(b'sv_rcon_password',updated)
    def test_unknown_owner_commands_are_preserved_but_never_executed(self):
        raw=b'echo "NOT_EXECUTED"\nexec "other.cfg"\nsv_custom_option "future"\n'
        updated=transform_owner(raw,self.values,'8303')
        self.assertIn(b'NOT_EXECUTED',updated)
        private=private_configuration(updated,self.values,'8303','a'*30)
        for value in [b'NOT_EXECUTED',b'exec ',b'sv_custom_option']:self.assertNotIn(value,private)
    def test_private_econ_is_loopback_and_never_uses_an_owner_password(self):
        private=private_configuration(b'ec_bindaddr 0.0.0.0\nec_port 8888\nec_password old\n',self.values,'37940','a'*30)
        self.assertIn(b'ec_bindaddr "127.0.0.1"',private);self.assertIn(b'ec_port "37940"',private)
        self.assertNotIn(b'old',private);self.assertIn(b'ec_password "'+b'a'*30+b'"',private)
        self.assertIn(b'sv_register "0"',private)
    def test_duplicate_invalid_and_overlong_preferences_reject(self):
        for raw in [b'sv_timelimit 1\nsv_timelimit 2\n',b'sv_scorelimit -1\n',b'sv_vote_kick 2\n',b'sv_scorelimit 20;shutdown\n',b'sv_motd "unterminated',b'x'*65537,b'\xff',b'\0']:
            with self.subTest(raw=raw[:30]),self.assertRaises(ValueError):parse_owner(raw)
    def test_quote_boundaries_and_string_literals(self):
        self.assertEqual(quote('x";shutdown'),'"x\\";shutdown"')
        for value in ['x\n','x\0','x\r','x\x7f']:
            with self.subTest(value=value),self.assertRaises(ValueError):quote(value)
    def test_unknown_or_broken_private_credential_rejects(self):
        for value in ['','a'*29,'a'*31,'g'*30,'a'*29+'\n']:
            with self.subTest(value=value),self.assertRaises(ValueError):private_configuration(b'',self.values,'8303',value)
