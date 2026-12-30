from pathlib import Path
import tempfile
import unittest
import xml.etree.ElementTree as ET

namespace={}
games=Path(__file__).resolve().parents[2]
exec((games/'nativeruntime/bounded_file.py').read_text(),namespace)
exec(Path(__file__).with_name('gtac.py').read_text(),namespace)


class GTACConfigurationTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);self.file=self.root/'server.xml'
        self.values={'SERVER_NAME':'Test <owner> & friends','MAX_PLAYERS':'32','LAN_ONLY':'true','GAME_TYPE':'gta:iii'}
    def configure(self):namespace['configure_gtac'](self.root,self.root,self.values,'32170')
    def test_owner_resources_survive_managed_network_fields(self):
        self.file.write_text('<server><!-- owner --><port>1</port><httpport>2</httpport><resources><resource src="owner"/></resources><cvar name="traffic" value="0"/></server>')
        self.configure();root=ET.fromstring(self.file.read_bytes())
        self.assertEqual(root.findtext('port'),'32170');self.assertEqual(root.findtext('httpport'),'32170')
        self.assertEqual(root.findtext('rcon'),'false');self.assertEqual(root.findtext('servername'),self.values['SERVER_NAME'])
        self.assertEqual(root.findtext('serverbrowser'),'false');self.assertEqual(root.find('resources/resource').get('src'),'owner')
        self.assertEqual(root.find('cvar').get('value'),'0');self.assertIn('<!-- owner -->',self.file.read_text())
        self.values['LAN_ONLY']='false';self.configure();self.assertEqual(ET.fromstring(self.file.read_bytes()).findtext('serverbrowser'),'true')
    def test_duplicate_managed_fields_entities_and_invalid_xml_fail_without_overwrite(self):
        for raw in [b'<server><port>1</port><port>2</port></server>',b'<!DOCTYPE server [<!ENTITY x "bad">]><server>&x;</server>',b'<other/>',b'<server>',b'x'*131073,b'\xff']:
            self.file.write_bytes(raw)
            with self.assertRaises((ValueError,UnicodeError,ET.ParseError)):self.configure()
            self.assertEqual(self.file.read_bytes(),raw)
    def test_linked_configuration_never_changes_target(self):
        target=self.root/'target';target.write_bytes(b'owner');self.file.symlink_to(target)
        with self.assertRaises(OSError):self.configure()
        self.assertEqual(target.read_bytes(),b'owner')
