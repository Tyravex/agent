"""Exercise real descriptor-safe configuration and installation with temporary fixtures."""
import json, os, tempfile, unittest
from pathlib import Path
from unittest.mock import patch


class SRB2Boundaries(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.base = self.root / 'project'
        self.base.mkdir()
        self.values = {'SERVER_NAME': 'Fixture', 'MAX_PLAYERS': '4', 'MAP_NAME': 'map01'}

    def tearDown(self):
        self.tmp.cleanup()

    def test_fixed_binary_and_port_after_owner_settings(self):
        (self.base / '.srb2').mkdir()
        old = 'servername "Owner"\nmaxplayers 2\n'
        (self.base / '.srb2/dconfig.cfg').write_text(old)
        with patch.object(os, 'execv') as execute:
            launch_srb2(self.base, self.values, '33395')
        self.assertEqual(execute.call_args.args[0], '/opt/tyravex/srb2/lsrb2d')
        args = execute.call_args.args[1]
        self.assertEqual(args[args.index('-port') + 1], '33395')
        self.assertEqual(args[args.index('+maxplayers') + 1], '4')
        self.assertEqual((self.base / '.srb2/dconfig.cfg').read_text(), old)

    def test_rejects_argument_and_map_injections(self):
        for field, value in [('SERVER_NAME', 'a";quit'), ('SERVER_NAME', 'a\nquit'), ('MAP_NAME', '../x'), ('MAP_NAME', 'map01;quit')]:
            with self.subTest(field=field, value=value), self.assertRaises(ValueError):
                launch_srb2(self.base, {**self.values, field: value}, '33395')

    def test_rejects_linked_config_without_touching_target(self):
        (self.base / '.srb2').mkdir()
        target = self.root / 'outside'
        target.write_text('keep')
        (self.base / '.srb2/dconfig.cfg').symlink_to(target)
        with self.assertRaises(OSError):
            launch_srb2(self.base, self.values, '33395')
        self.assertEqual(target.read_text(), 'keep')

    def test_rejects_linked_state_directory(self):
        outside = self.root / 'outside'
        outside.mkdir()
        (self.base / '.srb2').symlink_to(outside, target_is_directory=True)
        with self.assertRaises(OSError):
            launch_srb2(self.base, self.values, '33395')
        self.assertEqual(list(outside.iterdir()), [])


class SRB2InstallBoundaries(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name) / 'app'
        self.root.mkdir()
        self.runtime = self.root.parent / 'runtime'
        (self.runtime / 'server').mkdir(parents=True)
        (self.runtime / 'server/data.txt').write_text('test fixture')
        (self.runtime / '.tyravex-identity.json').write_text(json.dumps({'sourceCommit': ENGINE, 'sourceZip': {'sha256': SOURCE_SHA}}))
        self.recipe = {'id': 'srb2', 'eggKey': 'tyravex.srb2.server', 'artifact': {'sha256': SOURCE_SHA}, 'binary': 'bin/srb2'}

    def tearDown(self):
        self.tmp.cleanup()

    def test_installs_only_to_empty_project(self):
        install(self.recipe, self.root, self.runtime)
        self.assertEqual((self.root / 'project/data.txt').read_text(), 'test fixture')
        with self.assertRaises(ValueError):
            install(self.recipe, self.root, self.runtime)

    def test_preserves_existing_owner_data(self):
        (self.root / 'project').mkdir()
        (self.root / 'project/owner').write_text('keep')
        with self.assertRaises(ValueError):
            install(self.recipe, self.root, self.runtime)
        self.assertEqual((self.root / 'project/owner').read_text(), 'keep')

    def test_rejects_identity_substitution(self):
        self.recipe['artifact']['sha256'] = '0' * 64
        with self.assertRaises(ValueError):
            install(self.recipe, self.root, self.runtime)
        self.assertFalse((self.root / 'project').exists())

    def test_rejects_linked_runtime_input(self):
        (self.runtime / 'server/link').symlink_to(self.runtime / 'server/data.txt')
        with self.assertRaises(ValueError):
            install(self.recipe, self.root, self.runtime)


unittest.main()
