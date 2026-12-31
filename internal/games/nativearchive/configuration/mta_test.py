"""Verify XML allocation, owner data and descriptor-safe private game settings."""
import os
from pathlib import Path
import stat
import tempfile
import unittest
import xml.etree.ElementTree as ET

namespace={}
module=Path(__file__).resolve().parents[2]
exec((module/'nativeruntime/bounded_file.py').read_text(encoding='utf-8'),namespace)
exec(Path(__file__).with_name('multi-theft-auto.py').read_text(encoding='utf-8'),namespace)


class MTAConfiguration(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.directory=Path(temporary.name)/'server';self.target=self.directory/'mods/deathmatch/mtaserver.conf';self.target.parent.mkdir(parents=True)
        self.values=dict(SERVER_NAME='Tyravex & owner',MAX_PLAYERS='8',LAN_ONLY='true',SERVER_PASSWORD='only-dummy-<secret>&')

    def configure(self):
        namespace['configure_mta'](self.directory,self.values,'32480')

    def test_owner_resources_and_options_persist_while_allocation_wins(self):
        self.target.write_bytes(b'<config><serverport>1</serverport><httpport>2</httpport><serverip>1.2.3.4</serverip><ase>1</ase><fpslimit>30</fpslimit><resource src="owner" startup="1"/></config>')
        self.configure();tree=ET.fromstring(self.target.read_bytes())
        for key,value in dict(serverport='32480',httpport='32482',serverip='0.0.0.0',ase='0',maxplayers='8',servername=self.values['SERVER_NAME'],password=self.values['SERVER_PASSWORD'],fpslimit='30').items():self.assertEqual(tree.findtext(key),value)
        self.assertEqual(tree.find('resource').attrib['src'],'owner')
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode),0o600)
        raw=self.target.read_bytes();self.configure();self.assertEqual(self.target.read_bytes(),raw)
        self.values['LAN_ONLY']='false';self.configure();self.assertEqual(ET.fromstring(self.target.read_bytes()).findtext('ase'),'1')

    def test_duplicate_entities_and_malformed_files_stay_unchanged(self):
        for raw in [b'<config><Port>1</Port><port>2</port></config>',b'<!DOCTYPE config [<!ENTITY x "expanded">]><config>&x;</config>',b'<!ENTITY x "bad"><config/>',b'<wrong/>',b'<config namespace="owner"/>',b'<config>',b'\xff',b'x'*131073]:
            self.target.write_bytes(raw)
            with self.assertRaises((ValueError,UnicodeError,ET.ParseError,OSError)):self.configure()
            self.assertEqual(self.target.read_bytes(),raw)

    def test_links_fifos_and_linked_parents_never_escape(self):
        outside=self.directory/'outside';outside.write_bytes(b'owner file');self.target.symlink_to(outside)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertEqual(outside.read_bytes(),b'owner file');self.target.unlink();os.mkfifo(self.target)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.target.unlink();self.target.parent.rmdir();self.target.parent.symlink_to(self.directory,target_is_directory=True)
        with self.assertRaises((ValueError,OSError)):self.configure()
        self.assertFalse((self.directory/'mtaserver.conf').exists())


if __name__=='__main__':unittest.main()
