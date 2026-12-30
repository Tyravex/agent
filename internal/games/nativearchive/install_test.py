import bz2
import copy
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("native_installer", Path(__file__).with_name("install.py"))
installer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(installer)


class ArchiveBoundaryTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.recipe = json.loads(Path(__file__).with_name("recipes").joinpath("assaultcube.json").read_text())
        self.recipe["binary"] = "bin/server"

    def artifact(self, entries):
        path = self.root / "input.tar.bz2"
        with tarfile.open(path, "w:bz2") as archive:
            for name, kind in entries:
                member = tarfile.TarInfo(name)
                member.type = kind
                member.mode = 0o4777
                if kind in (tarfile.SYMTYPE, tarfile.LNKTYPE):
                    member.linkname = "../../outside"
                if kind == tarfile.REGTYPE:
                    member.size = 4
                    archive.addfile(member, io.BytesIO(b"test"))
                else:
                    archive.addfile(member)
        return path

    def extract(self, entries):
        path = self.artifact(entries)
        destination = self.root / "stage"
        destination.mkdir()
        installer.extract_verified(path, destination, self.recipe["artifact"], "bin/server")
        return destination

    def test_extract_keeps_licenses_but_not_archive_modes(self):
        output = self.extract([("./bin/server", tarfile.REGTYPE), ("./LICENSE.txt", tarfile.REGTYPE)])
        self.assertEqual((output / "LICENSE.txt").read_bytes(), b"test")
        self.assertEqual((output / "bin/server").stat().st_mode & 0o7777, 0o755)
        self.assertEqual((output / "LICENSE.txt").stat().st_mode & 0o7777, 0o644)

    def test_rejects_traversal_absolute_alternate_paths_and_control_names(self):
        for name in ("../escape", "/absolute", "./../escape", "a/../b", "a//b", "a\\b", "C:/file", "bad\nname"):
            with self.subTest(name=name):
                path = self.artifact([(name, tarfile.REGTYPE)])
                target = self.root / ("target" + str(len(name)))
                target.mkdir(exist_ok=True)
                with self.assertRaises(ValueError):
                    installer.extract_verified(path, target, self.recipe["artifact"], "bin/server")
        self.assertFalse(self.root.parent.joinpath("escape").exists())

    def test_rejects_links_and_special_entries(self):
        for kind in (tarfile.SYMTYPE, tarfile.LNKTYPE, tarfile.FIFOTYPE, tarfile.CHRTYPE, tarfile.BLKTYPE):
            with self.subTest(kind=kind):
                path = self.artifact([("bad", kind)])
                with self.assertRaises(ValueError):
                    installer.extract_verified(path, self.root, self.recipe["artifact"], "bin/server")

    def test_rejects_duplicate_file(self):
        with self.assertRaises(ValueError):
            self.extract([("bin/server", tarfile.REGTYPE), ("./bin/server", tarfile.REGTYPE)])

    def test_rejects_entry_overflow_and_decompression_bomb(self):
        path = self.artifact([("a", tarfile.REGTYPE), ("b", tarfile.REGTYPE)])
        policy = {**self.recipe["artifact"], "maxEntries": 1}
        with self.assertRaises(ValueError):
            installer.extract_verified(path, self.root, policy, "bin/server")
        path.write_bytes(bz2.compress(b"\0" * 1000000))
        policy = {**self.recipe["artifact"], "maxUnpackedBytes": 32768}
        with self.assertRaises(ValueError):
            installer.extract_verified(path, self.root, policy, "bin/server")

    def test_existing_world_is_never_replaced_or_deleted(self):
        project = self.root / "project"
        project.mkdir()
        world = project / "world.dat"
        world.write_bytes(b"original world")
        with patch.object(installer, "download") as download:
            with self.assertRaises(ValueError):
                installer.install(self.recipe, self.root)
            download.assert_not_called()
        self.assertEqual(world.read_bytes(), b"original world")

    def test_failed_install_keeps_empty_project_and_cleans_staging(self):
        project = self.root / "project"
        project.mkdir()
        with patch.object(installer, "download", side_effect=ValueError("NATIVE_ARTIFACT_INTEGRITY_FAILED")):
            with self.assertRaises(ValueError):
                installer.install(self.recipe, self.root)
        self.assertEqual(list(self.root.iterdir()), [project])

    def test_rename_detects_owner_write_during_install(self):
        source = self.artifact([("bin/server", tarfile.REGTYPE)])
        def fake_download(artifact, destination):
            destination.write_bytes(source.read_bytes())
        actual_extract = installer.extract_verified
        def during_extract(*args):
            actual_extract(*args)
            (self.root / "project").mkdir()
            (self.root / "project/world.dat").write_bytes(b"concurrent world")
        with patch.object(installer, "download", side_effect=fake_download), patch.object(installer, "extract_verified", side_effect=during_extract):
            with self.assertRaises(ValueError):
                installer.install(self.recipe, self.root)
        self.assertEqual((self.root / "project/world.dat").read_bytes(), b"concurrent world")

    def test_xz_is_bounded_and_rejects_truncation_and_trailing_streams(self):
        import lzma
        source = self.artifact([("bin/server", tarfile.REGTYPE)])
        tar_bytes = bz2.decompress(source.read_bytes())
        path = self.root / "input.tar.xz"
        valid = lzma.compress(tar_bytes)
        path.write_bytes(valid)
        policy = {**self.recipe["artifact"], "format": "tar.xz"}
        destination = self.root / "xz-valid"
        destination.mkdir()
        installer.extract_verified(path, destination, policy, "bin/server")
        self.assertEqual((destination / "bin/server").read_bytes(), b"test")
        for index, content in enumerate([valid[:-10], valid+b"trailing", lzma.compress(tar_bytes, filters=[{"id": lzma.FILTER_LZMA2, "dict_size": 256*1024*1024}])]):
            path.write_bytes(content)
            target = self.root / ("xz-reject-"+str(index));target.mkdir()
            with self.assertRaises((ValueError, EOFError, lzma.LZMAError)):
                installer.extract_verified(path, target, policy, "bin/server")
        path.write_bytes(lzma.compress(b"x"*200000))
        with self.assertRaises(ValueError):
            installer.extract_verified(path, self.root, {**policy, "maxUnpackedBytes":1024}, "bin/server")

    def test_gzip_is_bounded_and_rejects_bad_crc_truncation_and_trailing_data(self):
        import gzip
        source=self.artifact([("bin/server",tarfile.REGTYPE)])
        tar_bytes=bz2.decompress(source.read_bytes());valid=gzip.compress(tar_bytes)
        path=self.root/'input.tar.gz';path.write_bytes(valid)
        policy={**self.recipe['artifact'],'format':'tar.gz'}
        target=self.root/'gzip-valid';target.mkdir();installer.extract_verified(path,target,policy,'bin/server')
        self.assertEqual((target/'bin/server').read_bytes(),b'test')
        corrupted=bytearray(valid);corrupted[-8]^=1
        for index,content in enumerate([valid[:-8],bytes(corrupted),valid+b'trailing']):
            path.write_bytes(content);target=self.root/('gzip-bad-'+str(index));target.mkdir()
            with self.assertRaises((ValueError,EOFError,gzip.BadGzipFile)):
                installer.extract_verified(path,target,policy,'bin/server')
        path.write_bytes(gzip.compress(b'x'*1000000))
        with self.assertRaises(ValueError):
            installer.extract_verified(path,self.root,{**policy,'maxUnpackedBytes':1024},'bin/server')

    def test_only_reviewed_https_hosts_are_allowed(self):
        for url in ("file:///etc/passwd", "http://github.com/x", "https://github.com.evil.test/x", "https://user@github.com/x", "https://github.com:8443/x", "https://127.0.0.1/x"):
            with self.assertRaises(ValueError):
                installer.trusted_url(url)
        self.assertEqual(installer.trusted_url(self.recipe["artifact"]["url"]), self.recipe["artifact"]["url"])

    def test_size_and_digest_are_checked_before_archive_parsing(self):
        class Response(io.BytesIO):
            status = 200
            url = "https://github.com/assaultcube/test"
            headers = {}
        for body, size, digest in [(b"abc", 2, hashlib.sha256(b"abc").hexdigest()), (b"abc", 3, "0" * 64), (b"ab", 3, "0" * 64)]:
            with self.subTest(size=size, digest=digest), patch.object(installer, "build_opener") as opener:
                opener.return_value.open.return_value = Response(body)
                target = self.root / "download"
                target.unlink(missing_ok=True)
                with self.assertRaises(ValueError):
                    installer.download({"url": Response.url, "bytes": size, "sha256": digest}, target)


if __name__ == "__main__":
    unittest.main()
