"""Lightweight contract regressions; no Java process or Docker required."""
from pathlib import Path
import importlib.util
import unittest

source = Path(__file__).with_name('nanolimbo.py')
spec = importlib.util.spec_from_file_location('nanolimbo_configuration', source)
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)


class ConfigurationTests(unittest.TestCase):
    def configure(self, previous=b'', name='Tyravex NanoLimbo', maximum='16', port='32173'):
        captured = {}
        def managed(directory, parents, filename, update):
            self.assertEqual((parents,filename),([], 'settings.yml'))
            captured['bytes'] = update(previous)
        module._managed_file = managed
        module.configure_nanolimbo(Path('/app/project'), {'SERVER_NAME':name, 'MAX_PLAYERS':maximum}, port)
        return captured['bytes'].decode()

    def test_fresh_configuration_has_managed_allocation_and_private_logging(self):
        result = self.configure()
        self.assertIn('  port: 32173\n', result)
        self.assertIn('  ip: "0.0.0.0"\n', result)
        self.assertIn('maxPlayers: 16\n', result)
        self.assertIn('logPlayersIp: false\n', result)
        self.assertIn('  transportType: NIO\n', result)
        self.assertIn('infoForwarding:\n  type: NONE\n', result)

    def test_owner_values_and_multiline_text_survive_but_old_port_does_not(self):
        previous = b'''# Owner settings
bind:
  ip: localhost
  port: 1
maxPlayers: 999
logPlayersIp: true
dimension: OVERWORLD
ping:
  description: |
    old lobby description
  protocol: 47
  version: "Owner label"
joinMessage:
  enable: true
  text: |
    Welcome to the owner's lobby
'''
        result = self.configure(previous)
        self.assertIn('dimension: OVERWORLD\n',result)
        self.assertIn('  protocol: 47\n',result)
        self.assertIn('  version: "Owner label"\n',result)
        self.assertIn("    Welcome to the owner's lobby\n",result)
        self.assertNotIn('old lobby description',result)
        self.assertNotIn('  port: 1\n',result)
        self.assertEqual(result.count('\nbind:\n'),1)
        self.assertEqual(result.count('maxPlayers:'),1)
        self.assertEqual(self.configure(result.encode()),result)

    def test_names_are_quoted_as_data(self):
        result = self.configure(name='Lobby "x": # &anchor \\ server')
        self.assertIn('  description: "Lobby \\"x\\": # &anchor \\\\ server"\n',result)

    def test_ambiguous_yaml_is_rejected_without_rewriting(self):
        for previous in [b'bind:\n  port: 1\nbind:\n  port: 2\n',
                         b'"bind": {port: 1}\n', b'<<: *defaults\n',
                         b'---\nbind:\n  port: 1\n', b'...\n',
                         b'ping: {description: hi}\n',
                         b'ping:\n  protocol: 47\n  protocol: -1\n',
                         b'bind:\n\tport: 1\n', b'  bind:\n    port: 1\n',
                         b'dimension: END\x00\n', b'dimension: END\x0b\n',
                         b'dimension: END\rbind:\n', 'dimension: END\u2028bind:\n'.encode()]:
            with self.subTest(previous=previous), self.assertRaises(ValueError):
                self.configure(previous)

    def test_invalid_assignments_and_control_text_are_rejected(self):
        for kwargs in [{'port':'0'}, {'port':'65536'}, {'port':'1\nmaxPlayers: 1'},
                       {'maximum':'0'}, {'maximum':'257'}, {'maximum':'-1'},
                       {'name':'x\nport: 1'}, {'name':'x\t'}, {'name':'x'*61}]:
            with self.subTest(kwargs=kwargs), self.assertRaises(ValueError):
                self.configure(**kwargs)


if __name__ == '__main__':
    unittest.main()
