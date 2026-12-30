import io, tarfile, tempfile, unittest
from pathlib import Path
from runtime.dotnet10.install import extract_runtime


class DotnetRuntimeExtractionTests(unittest.TestCase):
    def archive(self, root, entries):
        p=root/'runtime.tar.gz'
        with tarfile.open(p,'w:gz') as archive:
            for name,kind,value in entries:
                m=tarfile.TarInfo(name);m.type=kind
                if kind==tarfile.REGTYPE:m.size=len(value);archive.addfile(m,io.BytesIO(value))
                else:m.linkname=value;archive.addfile(m)
        return p
    def test_regular_runtime_and_executable_permissions(self):
        with tempfile.TemporaryDirectory() as t:
            root=Path(t);p=self.archive(root,[('dotnet',tarfile.REGTYPE,b'ELF'),('shared/library.so',tarfile.REGTYPE,b'library')]);dest=root/'out';extract_runtime(p,dest)
            self.assertEqual((dest/'dotnet').read_bytes(),b'ELF');self.assertEqual((dest/'dotnet').stat().st_mode&0o777,0o755)
            self.assertEqual((dest/'shared/library.so').stat().st_mode&0o777,0o644)
    def test_links_traversal_and_duplicate_entries_rejected_before_publication(self):
        for name,kind,value in [('../dotnet',tarfile.REGTYPE,b'bad'),('/dotnet',tarfile.REGTYPE,b'bad'),('dotnet',tarfile.SYMTYPE,'/etc/passwd'),('dotnet',tarfile.LNKTYPE,'other'),('dotnet',tarfile.FIFOTYPE,'')]:
            with self.subTest(name=name,kind=kind),tempfile.TemporaryDirectory() as t:
                root=Path(t);p=self.archive(root,[(name,kind,value)])
                with self.assertRaises(ValueError):extract_runtime(p,root/'out')
                self.assertFalse((root/'out').exists())
        with tempfile.TemporaryDirectory() as t:
            root=Path(t);p=self.archive(root,[('dotnet',tarfile.REGTYPE,b'a'),('dotnet',tarfile.REGTYPE,b'b')])
            with self.assertRaises(ValueError):extract_runtime(p,root/'out')
    def test_missing_binary(self):
        with tempfile.TemporaryDirectory() as t:
            root=Path(t);p=self.archive(root,[('other',tarfile.REGTYPE,b'x')])
            with self.assertRaises(ValueError):extract_runtime(p,root/'out')
