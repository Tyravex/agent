"""Exercise managed ownership and real XML parsing without network or game startup."""
import unittest
import xml.etree.ElementTree as ET
from configuration import settings, parse_owner, transform_owner, PREFERENCES

class ConfigurationTests(unittest.TestCase):
    def setUp(self):
        self.values={'SERVER_NAME':'Tyravex RAGECOOP','MAX_PLAYERS':'16','DESCRIPTION':'','WELCOME_MESSAGE':'Welcome!','SERVER_LANGUAGE':'English'}
    def test_boundary_allocations(self):
        for port in ['1024','4499','65535']:
            self.assertEqual(settings(self.values,port)['Port'],port)
    def test_bad_allocations(self):
        for port in ['0','1023','65536','04499','4499;exec',' 4499','4499\n','+4499']:
            with self.subTest(port=port),self.assertRaises(ValueError):settings(self.values,port)
    def test_slot_bounds(self):
        for count in ['1','16','64']:self.assertEqual(settings(dict(self.values,MAX_PLAYERS=count),'4499')['MaxPlayers'],count)
        for count in ['0','65','08','+8','8 ']:
            with self.subTest(count=count),self.assertRaises(ValueError):settings(dict(self.values,MAX_PLAYERS=count),'4499')
    def test_managed_port_flags_and_identity_replace_owner_values(self):
        raw=b'<Settings><Port>1234</Port><AutoUpdate>true</AutoUpdate><UseZeroTier>true</UseZeroTier><Name>Owner</Name><MaxPlayers>99</MaxPlayers></Settings>'
        result=parse_owner(transform_owner(raw,self.values,'37948'))
        self.assertEqual(result['Port'],'37948');self.assertEqual(result['Name'],self.values['SERVER_NAME'])
        self.assertEqual(result['MaxPlayers'],'16');self.assertEqual(result['AutoUpdate'],'false');self.assertEqual(result['UseZeroTier'],'false')
    def test_gameplay_preferences_are_retained(self):
        result=parse_owner(transform_owner(b'<Settings><MaxLatency>321</MaxLatency><WeatherTimeSync>false</WeatherTimeSync><SpamLimit>17</SpamLimit></Settings>',self.values,'4499'))
        self.assertEqual(result['MaxLatency'],'321');self.assertEqual(result['WeatherTimeSync'],'false');self.assertEqual(result['SpamLimit'],'17')
    def test_unknown_settings_are_not_engine_inputs(self):
        result=parse_owner(transform_owner(b'<Settings><ResourceDirectory>/app/project/evil</ResourceDirectory></Settings>',self.values,'4499'))
        self.assertNotIn('ResourceDirectory',result)
    def test_all_network_services_and_updater_disabled(self):
        result=settings(self.values,'4499')
        for name in ['AutoUpdate','AnnounceSelf','UseZeroTier','UseP2P','UseVoice']:self.assertEqual(result[name],'false')
    def test_malformed_nested_and_duplicate_xml(self):
        for raw in [b'<bad/>',b'<Settings>',b'<Settings><Port>1</Port><Port>2</Port></Settings>',b'<Settings a="x"/>',b'<Settings><Name><nested/></Name></Settings>']:
            with self.subTest(raw=raw),self.assertRaises((ValueError,ET.ParseError)):parse_owner(raw)
    def test_xml_entities_and_doctype(self):
        for raw in [b'<!DOCTYPE Settings [<!ENTITY x SYSTEM "file:///secret">]><Settings><Name>&x;</Name></Settings>',b'<Settings>\x00</Settings>']:
            with self.subTest(raw=raw),self.assertRaises(ValueError):parse_owner(raw)
    def test_xml_text_is_escaped_without_interpretation(self):
        values=dict(self.values,DESCRIPTION='x <tag> & value')
        raw=transform_owner(b'',values,'4499');self.assertIn(b'&lt;tag&gt; &amp;',raw)
        self.assertEqual(parse_owner(raw)['Description'],values['DESCRIPTION'])
    def test_owner_document_size_and_element_limits(self):
        for raw in [b'x'*65537,b'<Settings>'+b'<x/>'*65+b'</Settings>']:
            with self.subTest(length=len(raw)),self.assertRaises(ValueError):parse_owner(raw)
    def test_bounded_canonical_gameplay_scalars(self):
        for key,value in [('MaxLatency','0'),('SpamLimit','1001'),('WeatherTimeSync','TRUE'),('NpcStreamingDistance','nan'),('SpamLimit','0008')]:
            raw=f'<Settings><{key}>{value}</{key}></Settings>'.encode()
            with self.subTest(key=key,value=value),self.assertRaises(ValueError):transform_owner(raw,self.values,'4499')
    def test_name_and_language_cannot_select_an_engine(self):
        for key,value in [('SERVER_NAME','a;shutdown'),('SERVER_NAME',''),('SERVER_LANGUAGE','../../engine')]:
            with self.subTest(key=key),self.assertRaises(ValueError):settings(dict(self.values,**{key:value}),'4499')
    def test_utf8_field_limit_and_controls(self):
        for key,value in [('DESCRIPTION','a'*257),('WELCOME_MESSAGE','a'*513),('DESCRIPTION','a\tvalue'),('DESCRIPTION',' trailing ')]:
            with self.subTest(key=key),self.assertRaises(ValueError):settings(dict(self.values,**{key:value}),'4499')

if __name__=='__main__':unittest.main(verbosity=2)
