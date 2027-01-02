"""Allocation-preserving XML configuration tests; no game process or network is needed."""
from pathlib import Path
import unittest
import xml.etree.ElementTree as ET
from configuration import (allocation_ports, transform_engine_config,
                                 transform_private_user_config, transform_server_config)


class ConfigurationTests(unittest.TestCase):
    def setUp(self):
        self.values = {"SERVER_NAME": "Tyravex Test", "MAX_PLAYERS": "8", "GAME_MODE": "3", "DIFFICULTY": "1", "JOIN_PASSWORD": ""}

    def test_network_override_preserves_unrelated_engine_settings(self):
        raw = b'<config><physics gravity="9.8"/><network-ports server-port="2759" server-discovery-port="2757" client-port="2758"/></config>'
        original = ET.fromstring(raw)
        actual = ET.fromstring(transform_engine_config(raw, "30100"))
        self.assertEqual(actual.find("network-ports").attrib, allocation_ports("30100"))
        original.remove(original.find("network-ports"))
        actual.remove(actual.find("network-ports"))
        self.assertEqual(ET.tostring(original), ET.tostring(actual))

    def test_port_pair_boundaries_and_client_collision(self):
        for port in ("1024", "2757", "2758", "2759", "65533", "65534"):
            with self.subTest(port=port):
                ports = allocation_ports(port)
                self.assertEqual(int(ports["server-discovery-port"]), int(port) + 1)
                self.assertEqual(len(set(ports.values())), 3)
                self.assertTrue(all(1024 <= int(value) <= 65535 for value in ports.values()))

    def test_reject_unassigned_or_ambiguous_ports(self):
        for port in ("0", "1023", "65535", "03000", "3000\n", "+3000", "3000;quit", 3000):
            with self.subTest(port=port), self.assertRaises(ValueError):
                allocation_ports(port)

    def test_first_boot_produces_versioned_config(self):
        root = ET.fromstring(transform_server_config(b"", self.values, "30100"))
        self.assertEqual(root.attrib, {"version": "6"})
        self.assertEqual(root.find("server-port").get("value"), "30100")
        self.assertEqual(root.find("server-name").get("value"), self.values["SERVER_NAME"])

    def test_owner_race_preferences_survive_port_override(self):
        old = b'<server-config version="6"><server-port value="9999"/><motd value="Hello &amp; welcome"/><track-voting value="false"/></server-config>'
        root = ET.fromstring(transform_server_config(old, self.values, "30100"))
        self.assertEqual(root.find("server-port").get("value"), "30100")
        self.assertEqual(root.find("motd").get("value"), "Hello & welcome")
        self.assertEqual(root.find("track-voting").get("value"), "false")

    def test_restart_reapplies_new_allocation_and_preserves_owner_settings(self):
        first = transform_server_config(b'<server-config version="6"><gp-track-count value="5"/></server-config>', self.values, "30100")
        second = ET.fromstring(transform_server_config(first, self.values, "30200"))
        self.assertEqual(second.find("server-port").get("value"), "30200")
        self.assertEqual(second.find("gp-track-count").get("value"), "5")

    def test_direct_mode_does_not_weaken_validation(self):
        root = ET.fromstring(transform_server_config(b'<server-config version="6"><validating-player value="false"/></server-config>', self.values, "30100"))
        self.assertEqual(root.find("validating-player").get("value"), "true")
        self.assertEqual(root.find("wan-server").get("value"), "false")
        self.assertEqual(root.find("ranked").get("value"), "false")

    def test_password_is_only_serialized_into_private_config(self):
        values = {**self.values, "JOIN_PASSWORD": "example-test-password"}
        root = ET.fromstring(transform_server_config(b"", values, "30100"))
        self.assertEqual(root.find("private-server-password").get("value"), values["JOIN_PASSWORD"])

    def test_reject_invalid_values(self):
        for key, value in (("SERVER_NAME", "name\nquit"), ("SERVER_NAME", "--wan-server"), ("MAX_PLAYERS", "21"), ("MAX_PLAYERS", "08"), ("DIFFICULTY", "4"), ("GAME_MODE", "2"), ("JOIN_PASSWORD", "short")):
            with self.subTest(key=key, value=value), self.assertRaises(ValueError):
                transform_server_config(b"", {**self.values, key: value}, "30100")

    def test_reject_ambiguous_owner_xml(self):
        for raw in (b'<server-config version="6"><server-port value="1"/><server-port value="2"/></server-config>', b'<server-config version="5"/>', b'<other/>', b'<server-config version="6"><server-port value="1"><child/></server-port></server-config>', b'<server-config version="6"><server-port value="1" extra="2"/></server-config>', b'<server-config version="6"><server-port value="1">text</server-port></server-config>'):
            with self.subTest(raw=raw), self.assertRaises(ValueError):
                transform_server_config(raw, self.values, "30100")

    def test_reject_entities_namespaces_and_invalid_encoding(self):
        samples = (b'<!DOCTYPE server-config [<!ENTITY x "sample">]><server-config version="6"/>', b'<server-config version="6" xmlns="urn:test"/>', b'<?xml version="1.0" encoding="utf-16"?><server-config version="6"/>', b'\xff\xfe<server-config/>', b'<server-config version="6">\0</server-config>')
        for raw in samples:
            with self.subTest(raw=raw), self.assertRaises(ValueError):
                transform_server_config(raw, self.values, "30100")

    def test_xml_size_and_depth_are_bounded(self):
        samples = (b" " * (128 * 1024 + 1), b'<server-config version="6">' + b'<entry>' * 18 + b'</entry>' * 18 + b'</server-config>')
        for raw in samples:
            with self.subTest(size=len(raw)), self.assertRaises(ValueError):
                transform_server_config(raw, self.values, "30100")

    def test_private_state_clears_extra_arguments_and_random_port(self):
        raw = b'<stkconfig version="8"><commandline value="--port=1"/><Network random-server-port="true" lobby-chat="false"/></stkconfig>'
        root = ET.fromstring(transform_private_user_config(raw))
        self.assertEqual(root.find("commandline").get("value"), "")
        self.assertEqual(root.find("Network").get("random-server-port"), "false")
        self.assertEqual(root.find("Network").get("lobby-chat"), "false")


if __name__ == "__main__":
    unittest.main(verbosity=2)
