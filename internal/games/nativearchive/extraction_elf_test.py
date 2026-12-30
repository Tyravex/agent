import tempfile
from pathlib import Path
import unittest
import importlib.util

spec=importlib.util.spec_from_file_location('installer',Path(__file__).with_name('install.py'))
installer=importlib.util.module_from_spec(spec);spec.loader.exec_module(installer)


class ElfBoundaryTests(unittest.TestCase):
    def setUp(self):
        temporary=tempfile.TemporaryDirectory();self.addCleanup(temporary.cleanup)
        self.root=Path(temporary.name);self.stage=self.root/'stage';self.stage.mkdir()
        self.source=self.root/'input'
        self.content=b'\x7fELF\x02\x01\x01'+b'\0'*11+b'\x3e\0'+b'payload'
        self.source.write_bytes(self.content)
        self.artifact={'format':'elf','bytes':len(self.content),'maxEntries':1,'maxUnpackedBytes':128}

    def extract(self, name='server'):
        installer.extract_verified(self.source,self.stage,self.artifact,name)

    def test_exact_executable_without_inherited_special_modes(self):
        self.extract();self.assertEqual((self.stage/'server').read_bytes(),self.content)
        self.assertEqual((self.stage/'server').stat().st_mode&0o7777,0o755)

    def test_no_traversal_or_parent_directory_writes(self):
        for name in ('../outside','/absolute','nested/server','bad\\name','bad\nname'):
            with self.subTest(name=name),self.assertRaises(ValueError):self.extract(name)
        self.assertFalse((self.root/'outside').exists())

    def test_no_overwrite_or_following_links(self):
        outside=self.root/'outside';outside.write_bytes(b'owner')
        (self.stage/'server').symlink_to(outside)
        with self.assertRaises(FileExistsError):self.extract()
        self.assertEqual(outside.read_bytes(),b'owner')

    def test_truncation_wrong_architecture_and_limits_rejected(self):
        for content in (b'MZbad',self.content[:12],self.content[:18]+b'\xb7\0'+self.content[20:]):
            self.source.write_bytes(content)
            with self.assertRaises(ValueError):self.extract()
        self.source.write_bytes(self.content);self.artifact['maxUnpackedBytes']=1
        with self.assertRaises(ValueError):self.extract()


if __name__=='__main__':unittest.main()
