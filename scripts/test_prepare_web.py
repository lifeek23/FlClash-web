import base64
import importlib.util
import json
from pathlib import Path
import stat
import tempfile
import unittest
from unittest.mock import patch

import prepare_web


class PatchBackupTests(unittest.TestCase):
    def test_binary_restore_and_created_file_cleanup(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            existing = root / 'web/sqlite3.wasm'
            existing.parent.mkdir()
            original = b'\x00asm\xff\x80\x00'
            existing.write_bytes(original)
            existing.chmod(0o640)
            unrelated = root / 'web/custom.txt'
            unrelated.write_text('keep me')
            created = root / 'web/new.js'
            manifest = root / '.web_patch_backup.json'
            with patch.multiple(prepare_web, FLCLASH_DIR=root, BACKUP_MANIFEST=manifest):
                backups, created_files = {}, []
                prepare_web.remember_target(backups, created_files, existing)
                prepare_web.remember_target(backups, created_files, created)
                existing.write_bytes(b'changed')
                existing.chmod(0o600)
                created.write_text('generated')
                prepare_web.write_manifest(backups, created_files)
                prepare_web.revert_patches()
            self.assertEqual(existing.read_bytes(), original)
            self.assertEqual(stat.S_IMODE(existing.stat().st_mode), 0o640)
            self.assertFalse(created.exists())
            self.assertEqual(unrelated.read_text(), 'keep me')
            self.assertFalse(manifest.exists())


if __name__ == '__main__':
    unittest.main()
