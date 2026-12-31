"""Known join credentials must not leak across output chunk boundaries."""
import unittest
from mta_supervisor import mta_redacted_chunks


class MTAPrivateConsole(unittest.TestCase):
    def test_every_token_boundary_is_redacted_without_losing_other_output(self):
        secret=b'only-dummy-secret';raw=b'prefix:'+secret+b'/'+secret+b':tail\n';expected=b'prefix:[REDACTED]/[REDACTED]:tail\n'
        for split in range(len(raw)+1):
            self.assertEqual(b''.join(mta_redacted_chunks([raw[:split],raw[split:]],secret)),expected)
        self.assertEqual(b''.join(mta_redacted_chunks([bytes([value]) for value in raw],secret)),expected)

    def test_empty_secret_and_partial_final_prefix_preserve_output(self):
        self.assertEqual(b''.join(mta_redacted_chunks([b'a',b'b\n'],b'')),b'ab\n')
        self.assertEqual(b''.join(mta_redacted_chunks([b'public-only-dum'],b'only-dummy-secret')),b'public-only-dum')

    def test_complete_public_lines_are_delivered_without_waiting_for_more_output(self):
        output = mta_redacted_chunks(iter([b'hello\n', b'world']), b'no-secret')
        self.assertEqual(next(output), b'hello\n')

    def test_large_line_is_bounded_and_still_redacted(self):
        chunks=[b'x'*4096]*32+[b'sec',b'ret\n']
        self.assertEqual(b''.join(mta_redacted_chunks(chunks,b'secret')),b'x'*131072+b'[REDACTED]\n')


class MTAProcessBoundary(unittest.TestCase):
    def test_child_rewrites_remain_private_and_oversized_input_is_discarded(self):
        import io, os, stat, sys, tempfile
        from pathlib import Path
        from types import SimpleNamespace
        from unittest.mock import patch
        from mta_supervisor import supervise_mta
        with tempfile.TemporaryDirectory() as temporary:
            marker=Path(temporary)/'native-rewrite.cfg'
            child="import os,sys,pathlib;pathlib.Path(sys.argv[1]).write_text('private fixture');print(os.environ['SERVER_PASSWORD'],flush=True);assert sys.stdin.readline()=='shutdown\\n';print('CLEAN_QUIT',flush=True)"
            capture=io.BytesIO()
            with patch.dict(os.environ,SERVER_PASSWORD='only-dummy-secret'), patch('mta_supervisor.sys.stdout',SimpleNamespace(buffer=capture)):
                code=supervise_mta(Path(sys.executable),['-c',child,str(marker)],io.BytesIO(b'x'*1026+bytes([10])+b'shutdown'+bytes([10])))
            self.assertEqual(code,0)
            self.assertEqual(stat.S_IMODE(marker.stat().st_mode),0o600)
            self.assertNotIn(b'only-dummy-secret',capture.getvalue())
            self.assertIn(b'CLEAN_QUIT',capture.getvalue())


if __name__=='__main__':unittest.main()
