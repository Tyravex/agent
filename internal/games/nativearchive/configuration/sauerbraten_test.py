"""Verify allocation, owner persistence, parser boundaries and private credentials."""
import os
from pathlib import Path
import stat
import tempfile
import unittest
import install as installer

namespace = {}
module = Path(__file__).resolve().parents[2]
exec((module / 'nativeruntime/bounded_file.py').read_text(encoding='utf-8'), namespace)
exec(Path(__file__).with_name('sauerbraten.py').read_text(encoding='utf-8'), namespace)


class SauerbratenConfiguration(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.base = Path(temporary.name) / 'project'
        self.directory = self.base / 'sauerbraten'
        self.directory.mkdir(parents=True)
        self.target = self.directory / 'server-init.cfg'
        self.private = self.base.parent / '.native-sauerbraten/managed.cfg'
        self.values = dict(SERVER_NAME='Tyravex Sauerbraten', MAX_PLAYERS='8',
                           LAN_ONLY='true', ADMIN_PASSWORD='only-test-secret-1234')

    def configure(self):
        namespace['configure_sauerbraten'](self.base, self.directory, self.values, '32178')

    def test_owner_settings_persist_and_ports_cannot_be_overridden(self):
        self.target.write_bytes(b'// owner\nservermotd "owner welcome"\nserverport 1\nupdatemaster 1\nmaxclients 99\n')
        self.configure()
        owner = self.target.read_bytes()
        self.assertIn(b'servermotd "owner welcome"', owner)
        self.assertNotIn(b'serverport 1', owner)
        raw = self.private.read_bytes()
        self.assertIn(b'serverport 32178\n', raw)
        self.assertIn(b'maxclients 8\n', raw)
        self.assertIn(b'publicserver 1\n', raw)
        self.assertIn(b'updatemaster 0\n', raw)
        self.assertNotIn(self.values['ADMIN_PASSWORD'].encode(), owner)
        self.assertEqual(stat.S_IMODE(self.private.stat().st_mode), 0o600)
        self.assertEqual(stat.S_IMODE(self.target.stat().st_mode), 0o600)
        self.configure()
        self.assertEqual(owner, self.target.read_bytes())
        self.values.update(LAN_ONLY='false', ADMIN_PASSWORD='')
        self.configure()
        self.assertIn(b'updatemaster 1\n', self.private.read_bytes())
        self.assertIn(b'adminpass ""\n', self.private.read_bytes())

    def test_ambiguous_scripts_are_rejected_without_replacing_owner_data(self):
        invalid = [b'\xff', b'x'*131073, b'servermotd "open', b'foo = [\n',
            b'foo = (serverport 1)', b'exec "owner.cfg"', b'servermotd $serverport',
            b'servermotd @value', b'servermotd "a^"; serverport 1"', b'serverport\r1',
            b'servermotd "line\xe2\x80\xa8break"', b'alias serverport [result 1]']
        for raw in invalid:
            with self.subTest(raw=raw[:60]):
                self.target.write_bytes(raw)
                with self.assertRaises((ValueError, UnicodeError, OSError)):
                    self.configure()
                self.assertEqual(self.target.read_bytes(), raw)
                self.assertFalse(self.private.exists())

    def test_name_and_password_cannot_inject_cubescript(self):
        for name in ['', 'x;y', 'x$z', 'x^z', 'x[z]', 'x(z)', 'x"z', 'x\u2028z', 'x\nz']:
            with self.subTest(name=name):
                self.values['SERVER_NAME'] = name
                with self.assertRaises(ValueError):
                    self.configure()
                self.assertFalse(self.target.exists())
        self.values['SERVER_NAME'] = 'Sauerbraten Żółw'
        for password in ['short', 'bad"password-1234', '$bad-password-1234', 'x'*65]:
            self.values['ADMIN_PASSWORD'] = password
            with self.assertRaises(ValueError):
                self.configure()
        self.values['ADMIN_PASSWORD'] = 'valid-test-password'
        self.configure()
        self.assertIn('Żółw'.encode(), self.private.read_bytes())

    def test_links_and_fifos_do_not_escape_or_block(self):
        outside = self.base.parent / 'outside'
        outside.write_bytes(b'owner file')
        self.target.symlink_to(outside)
        with self.assertRaises((OSError, ValueError)):
            self.configure()
        self.assertEqual(outside.read_bytes(), b'owner file')
        self.target.unlink()
        os.mkfifo(self.target)
        with self.assertRaises((OSError, ValueError)):
            self.configure()
        self.target.unlink()
        self.private.parent.symlink_to(self.directory, target_is_directory=True)
        with self.assertRaises((OSError, ValueError)):
            self.configure()


class SourceForgeBoundary(unittest.TestCase):
    def test_only_exact_https_sourceforge_and_one_mirror_label(self):
        for url in ['https://downloads.sourceforge.net/project/sauerbraten/a',
                    'https://altushost-net.dl.sourceforge.net/project/sauerbraten/a?ts=1']:
            self.assertEqual(installer.trusted_url(url), url)
        for url in ['http://downloads.sourceforge.net/a', 'https://evil.sourceforge.net/a',
                    'https://a.b.dl.sourceforge.net/a', 'https://dl.sourceforge.net/a',
                    'https://x.dl.sourceforge.net.evil.org/a', 'https://downloads.sourceforge.net@evil.org/a',
                    'https://user:pass@downloads.sourceforge.net/a', 'https://downloads.sourceforge.net:444/a',
                    'https://downloads.sourceforge.net/a#fragment', 'https://127.0.0.1/a']:
            with self.subTest(url=url), self.assertRaises(ValueError):
                installer.trusted_url(url)


if __name__ == '__main__':
    unittest.main()
