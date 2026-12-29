import unittest
from tags import select


class Tags(unittest.TestCase):
    def test_channels(self):
        self.assertEqual(select('refs/heads/main', 'a'*40), ['edge', 'sha-' + 'a'*12])
        self.assertEqual(select('refs/tags/v0.1.0-alpha.1', ''), ['v0.1.0-alpha.1'])
        self.assertEqual(select('refs/tags/v1.0.0', ''), ['v1.0.0', 'latest'])

    def test_rejected(self):
        for ref in ['refs/heads/other', 'refs/tags/v01.2.3', 'refs/tags/v1.2.3-01',
                    'refs/tags/v1.2', 'refs/tags/v1.2.3+build', 'refs/tags/v1.2.3,latest']:
            with self.assertRaises(ValueError):
                select(ref, 'a'*40)
