"""Decode normal publisher-format discovery fixtures and reject unusable replies."""
import struct
import unittest
from server_query import DISCOVERY_REQUEST, parse_response


def fixture(name=b"Tyravex Test", track=b"", **changes):
    values = {"maximum": 8, "current": 0, "port": 30100, "difficulty": 1,
              "mode": 3, "password": 0, "busy": 0, **changes}
    return (struct.pack("!IB", 6, len(name)) + name
            + struct.pack("!BBHBBBB", *(values[key] for key in ("maximum", "current", "port", "difficulty", "mode", "password", "busy")))
            + bytes([len(track)]) + track)


class QueryTests(unittest.TestCase):
    def test_normal_request_matches_publisher_length_prefix(self):
        self.assertEqual(DISCOVERY_REQUEST[0], len(DISCOVERY_REQUEST) - 1)
        self.assertEqual(DISCOVERY_REQUEST[1:], b"stk-server")

    def test_normal_empty_lobby(self):
        result = parse_response(fixture())
        self.assertEqual((result["port"], result["maximum"], result["current"]), (30100, 8, 0))
        self.assertFalse(result["password"])

    def test_normal_in_progress_race(self):
        result = parse_response(fixture(track=b"lighthouse", current=2, busy=1, password=1))
        self.assertEqual(result["track"], "lighthouse")
        self.assertEqual(result["current"], 2)
        self.assertTrue(result["busy"])
        self.assertTrue(result["password"])

    def test_incomplete_or_extra_replies_are_unusable(self):
        valid = fixture()
        for size in range(len(valid)):
            with self.subTest(size=size), self.assertRaises((ValueError, UnicodeError)):
                parse_response(valid[:size])
        with self.assertRaises(ValueError):
            parse_response(valid + b"extra")

    def test_invalid_display_values_are_not_returned(self):
        samples = (fixture(maximum=0), fixture(current=9), fixture(difficulty=4), fixture(port=0), fixture(name=b"Test\nserver"))
        for sample in samples:
            with self.subTest(sample=sample), self.assertRaises(ValueError):
                parse_response(sample)


if __name__ == "__main__":
    unittest.main(verbosity=2)
