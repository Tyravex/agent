import os,tempfile,unittest
from pathlib import Path
if os.name!='nt':
    from launch import checked_world,fixed_link

@unittest.skipIf(os.name=='nt','Linux file-boundary acceptance runs separately')
class LaunchTests(unittest.TestCase):
    def test_regular_world_is_accepted(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);(root/'save.dat').write_bytes(b'data');checked_world(root)
    def test_root_symlink_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);(root/'data').mkdir();(root/'link').symlink_to(root/'data')
            with self.assertRaises(ValueError):checked_world(root/'link')
    def test_child_symlink_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);(root/'link').symlink_to('/tmp')
            with self.assertRaises(ValueError):checked_world(root)
    def test_hardlink_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);(root/'a').write_bytes(b'a');os.link(root/'a',root/'b')
            with self.assertRaises(ValueError):checked_world(root)
    def test_fifo_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);os.mkfifo(root/'pipe')
            with self.assertRaises(ValueError):checked_world(root)
    def test_oversized_sparse_world_is_rejected(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name)
            with (root/'huge').open('wb') as stream:stream.truncate(768*1024**2+1)
            with self.assertRaises(ValueError):checked_world(root)
    def test_fixed_link_can_be_retained(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);fixed_link(root/'link',root/'target');fixed_link(root/'link',root/'target')
    def test_link_cannot_be_retargeted(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);fixed_link(root/'link',root/'target')
            with self.assertRaises(ValueError):fixed_link(root/'link',root/'other')
    def test_real_private_directory_is_not_overwritten(self):
        with tempfile.TemporaryDirectory() as name:
            root=Path(name);(root/'data').mkdir()
            with self.assertRaises(ValueError):fixed_link(root/'data',root/'other')
