"""The private console cannot become a host shell or redirect authentication."""
import unittest
from unittest.mock import Mock,patch
from econ import EconChannel

class EconTests(unittest.TestCase):
    def test_configuration_rejects_ambiguous_ports_and_credentials(self):
        for port,credential in [(True,'a'*30),('8303','a'*30),(0,'a'*30),(65536,'a'*30),(8303,'bad')]:
            with self.subTest(port=port),self.assertRaises(ValueError):EconChannel(port,credential)
    def test_only_loopback_receives_the_protocol_credential(self):
        sock=Mock();sock.recv.side_effect=[b'Enter password:',b'Authentication successful.',b'']
        with patch('econ.socket.create_connection',return_value=sock) as connect:
            channel=EconChannel(8303,'a'*30);channel.connect()
            connect.assert_called_once_with(('127.0.0.1',8303),timeout=1)
            sock.sendall.assert_any_call(b'a'*30+b'\n');channel.close()
    def test_safe_commands_are_exact_application_input(self):
        channel=EconChannel(8303,'a'*30);channel.connection=Mock();channel.send(b'echo hello')
        channel.connection.sendall.assert_called_once_with(b'echo hello\n');channel.close()
    def test_oversized_and_control_input_is_never_sent(self):
        channel=EconChannel(8303,'a'*30);channel.connection=Mock()
        for value in [b'',b'a'*1025,b'echo x\nshutdown',b'x\r',b'x\0',b'x\x7f']:
            with self.subTest(value=value[:25]),self.assertRaises(ValueError):channel.send(value)
        channel.connection.sendall.assert_not_called();channel.close()
    def test_internal_settings_and_nested_script_commands_are_rejected(self):
        channel=EconChannel(8303,'a'*30);channel.connection=Mock()
        for value in [b'password',b'ec_password',b'EC_PORT 42',b'toggle sv_port 1 2',b'echo hi;exec private.cfg',b'sv_rcon_password',b'bindaddr 0.0.0.0',b'logfile /tmp/other',b'change_map ../../project/untrusted',b'sv_map untrusted',b'sv_maprotation untrusted',b'sv_register 1',b'add_path /app/project']:
            with self.subTest(value=value),self.assertRaises(ValueError):channel.send(value)
        channel.connection.sendall.assert_not_called();channel.close()
    def test_managed_stop_cannot_bypass_other_managed_settings(self):
        channel=EconChannel(8303,'a'*30);channel.connection=Mock()
        with self.assertRaises(ValueError):channel.send(b'ec_password change',managed_stop=True)
        channel.send(b'shutdown',managed_stop=True)
        channel.connection.sendall.assert_called_once_with(b'shutdown\n');channel.close()
    def test_a_closed_channel_never_reports_a_command_delivery(self):
        channel=EconChannel(8303,'a'*30)
        with self.assertRaises(OSError):channel.send(b'status')
