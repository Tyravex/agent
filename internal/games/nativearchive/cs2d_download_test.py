import unittest
from cs2d_download import cs2d_client_download_url, CS2D_CLIENT_URL


class CS2DDownloadBoundary(unittest.TestCase):
    def test_only_exact_version_and_origin(self):
        value=cs2d_client_download_url('<a href="get.php?get=cs2d_1018_linux.zip&amp;p=1&amp;cid=1234">Download</a>')
        self.assertEqual(value, CS2D_CLIENT_URL+'&cid=1234')

    def test_rejects_untrusted_or_changed_links(self):
        for value in ['https://evil.test/get.php?get=cs2d_1018_linux.zip&p=1&cid=1',
                      'get.php?get=cs2d_latest_linux.zip&p=1&cid=1',
                      'get.php?get=cs2d_1018_linux.zip&p=1&cid=1&cid=2',
                      'get.php?get=cs2d_1018_linux.zip&p=1&cid=1&shell=bad',
                      'http://www.unrealsoftware.de/get.php?get=cs2d_1018_linux.zip&p=1&cid=1',
                      'get.php?get=cs2d_1018_linux.zip&p=1&cid=1#fragment']:
            with self.subTest(value=value), self.assertRaises(ValueError):
                cs2d_client_download_url('<a href="'+value+'">Download</a>')

    def test_bounded_metadata(self):
        with self.assertRaises(ValueError): cs2d_client_download_url('a'*131073)
