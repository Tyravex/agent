import copy,unittest
from configuration import transform,parse,integer

DEFAULTS=b'SERVER_PORT=30303\nALLOW_SERVER_RESET=1\nAUTOSAVE_TIME=300\nLEVEL_TIMEOUT_TIME=120\nSTAR_DENSITY=30\nHYPERSPACE_TIME=6\nHYPERSPACE_TIME_LIMIT=30\n'
VALUES={'AUTOSAVE_SECONDS':'300','LEVEL_TIMEOUT_SECONDS':'120'}
class ConfigurationTests(unittest.TestCase):
    def test_managed_port_reset_and_intervals_replace_owner_fields(self):
        result=parse(transform(DEFAULTS,b'SERVER_PORT=1234\nALLOW_SERVER_RESET=1\nAUTOSAVE_TIME=1\nSTAR_DENSITY=55\n',VALUES,'37954'))
        self.assertEqual((result['SERVER_PORT'],result['ALLOW_SERVER_RESET'],result['AUTOSAVE_TIME'],result['STAR_DENSITY']),('37954','0','300','55'))
    def test_empty_owner_retains_original_immutable_defaults(self):
        self.assertEqual(parse(transform(DEFAULTS,b'',VALUES,'37954'))['HYPERSPACE_TIME'],'6')
    def test_unknown_owner_keys_are_not_engine_inputs(self):
        self.assertNotIn('INJECTED_SCRIPT',parse(transform(DEFAULTS,b'INJECTED_SCRIPT=owner.jar\n',VALUES,'37954')))
    def test_duplicate_keys_are_rejected(self):
        with self.assertRaises(ValueError):parse(b'STAR_DENSITY=1\nSTAR_DENSITY=2\n')
    def test_oversized_input_is_rejected(self):
        with self.assertRaises(ValueError):parse(b'A'*32769)
    def test_nul_and_control_values_are_rejected(self):
        for raw in [b'A=bad\0',b'A=bad\tvalue',b'A=bad\x1bvalue',b'A=bad\x7fvalue']:
            with self.subTest(raw=raw),self.assertRaises(ValueError):parse(raw)
    def test_bad_keys_are_rejected(self):
        for raw in [b'../A=1',b'lower=1',b'A=1\nmalformed',b'=1']:
            with self.subTest(raw=raw),self.assertRaises(ValueError):parse(raw)
    def test_invalid_utf8_is_rejected(self):
        with self.assertRaises(UnicodeError):parse(b'A=\xff')
    def test_integer_canonical_form_is_required(self):
        for value in ['0300','+300',' 300','300 ','3e2','300.0','-1','1\n0']:
            with self.subTest(value=value),self.assertRaises(ValueError):integer(value,10,3600)
    def test_outside_ranges_are_rejected(self):
        for value in ['9','3601']:
            with self.subTest(value=value),self.assertRaises(ValueError):integer(value,10,3600)
    def test_port_bounds_are_required(self):
        for port in ['0','1023','65536','037954','37954\n']:
            with self.subTest(port=port),self.assertRaises(ValueError):transform(DEFAULTS,b'',VALUES,port)
    def test_bounded_owner_gameplay_preferences(self):
        for raw in [b'STAR_DENSITY=101',b'HYPERSPACE_TIME=0',b'HYPERSPACE_TIME_LIMIT=601']:
            with self.subTest(raw=raw),self.assertRaises(ValueError):transform(DEFAULTS,raw,VALUES,'37954')
    def test_cross_field_hyperspace_consistency(self):
        with self.assertRaises(ValueError):transform(DEFAULTS,b'HYPERSPACE_TIME=60\nHYPERSPACE_TIME_LIMIT=10\n',VALUES,'37954')
    def test_bom_and_comments_are_accepted(self):
        self.assertEqual(parse(b'\xef\xbb\xbf-- note\nA=1\r\n'),{'A':'1'})
    def test_private_defaults_require_management_fields(self):
        with self.assertRaises(ValueError):transform(b'A=1',b'',VALUES,'37954')
