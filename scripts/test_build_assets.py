import base64
import gzip
import hashlib
import json
from pathlib import Path
import tempfile
import unittest

import brotli
from optimize_web import optimize
from release_version import release_version


class BuildAssetsTests(unittest.TestCase):
    def test_integrity_compression_and_repeat_build(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / "index.html").write_text("<html></html>")
            data = b"const payload = 'public assets';\n" * 500
            (root / "main.dart.abcdef123456.js").write_bytes(data)
            hashed = "font." + hashlib.sha256(data).hexdigest()[:8] + ".ttf"
            (root / hashed).write_bytes(data)
            args = (root, "a" * 40, "b" * 40)
            manifest = optimize(*args)
            first = {p.name: p.read_bytes() for p in root.iterdir()}
            self.assertEqual(gzip.decompress(first["main.dart.abcdef123456.js.gz"]), data)
            self.assertEqual(brotli.decompress(first["main.dart.abcdef123456.js.br"]), data)
            self.assertTrue(manifest["assets"][hashed]["immutable"])
            self.assertFalse(manifest["assets"]["main.dart.abcdef123456.js"]["immutable"])
            expected = "sha256-" + base64.b64encode(hashlib.sha256(data).digest()).decode()
            self.assertEqual(manifest["assets"]["main.dart.abcdef123456.js"]["integrity"], expected)
            optimize(*args)
            self.assertEqual(first, {p.name: p.read_bytes() for p in root.iterdir()})
            self.assertNotIn("flclash-assets.json", json.loads(first["flclash-assets.json"])["assets"])

    def test_versions_preserve_upstream_prefix(self):
        self.assertEqual(release_version("v0.9.5", 1), "0.9.5-web.1")
        self.assertEqual(release_version("0.9.6+3", 12), "0.9.6-web.12")
        for version, revision in (("0.9.5-web.1", 1), ("0.9.5", "bad"), ("0.9.5", 0)):
            with self.assertRaises(ValueError):
                release_version(version, revision)

    def test_rejects_missing_assets_and_unpinned_revisions(self):
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                optimize(tmp, "a" * 40, "b" * 40)
            Path(tmp, "index.html").write_text("<html></html>")
            with self.assertRaises(ValueError):
                optimize(tmp, "main", "b" * 40)


if __name__ == "__main__":
    unittest.main()
