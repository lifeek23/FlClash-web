import base64
import importlib.util
import json
from pathlib import Path
import stat
import subprocess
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


class AsyncFileConsumerTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.sources = {}
        for relative in prepare_web.ASYNC_FILE_PATCHES:
            result = subprocess.run(
                ['git', '-C', str(prepare_web.FLCLASH_DIR), 'show', f'HEAD:{relative}'],
                capture_output=True,
            )
            if result.returncode:
                raise unittest.SkipTest('The upstream FlClash submodule is needed for patch integration tests')
            cls.sources[relative] = result.stdout

    def fixture(self, root):
        for relative, content in self.sources.items():
            target = root / relative
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(content)
            target.chmod(0o640)

    def test_apply_async_consumers_and_restore_exact_upstream(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.fixture(root)
            manifest = root / '.web_patch_backup.json'
            with patch.multiple(prepare_web, FLCLASH_DIR=root, BACKUP_MANIFEST=manifest):
                with patch.object(prepare_web, '_apply_patches',
                                  side_effect=lambda backups, _: prepare_web.patch_async_file_consumers(backups)):
                    prepare_web.apply_patches()
                contents = {name: (root / name).read_text() for name in self.sources}
                task = contents['lib/common/task.dart']
                self.assertIn('if (!await file.exists())', task)
                self.assertIn('return file.readAsString();', task)
                self.assertNotIn('_readTextFile(', task)
                spill = contents['lib/core/spill.dart']
                self.assertIn('Future<Map<String, Object?>> _readSpilledResponse(', spill)
                self.assertIn('.convert(await file.readAsBytes())', spill)
                self.assertIn('return await file.readAsString();', spill)
                self.assertEqual(spill.count('await file.delete();'), 2)
                self.assertNotIn('readAsBytesSync()', spill)
                self.assertNotIn('readAsStringSync()', spill)
                self.assertNotIn('deleteSync()', spill)
                self.assertIn('await mFile.readAsBytes()', contents['lib/views/profiles/profiles.dart'])
                counts = contents['lib/views/dashboard/widgets/profile_detail.dart']
                self.assertIn('Future<ConfigCounts?> _countConfigFile', counts)
                self.assertIn('await file.length()', counts)
                self.assertIn('loadYaml(await file.readAsString())', counts)
                providers = contents['lib/views/proxies/providers.dart']
                self.assertIn('WidgetsBinding.instance.addPostFrameCallback', providers)
                self.assertIn('if (mounted)', providers)
                self.assertIn('provider.path != probedProvider.path', providers)
                self.assertIn('provider.updateAt != probedProvider.updateAt', providers)
                self.assertIn('remoteProviderOf(probedProvider)', providers)
                first = {name: (root / name).read_bytes() for name in self.sources}
                prepare_web.patch_async_file_consumers({})
                self.assertEqual(first, {name: (root / name).read_bytes() for name in self.sources})
                prepare_web.revert_patches()
            for relative, original in self.sources.items():
                target = root / relative
                self.assertEqual(target.read_bytes(), original)
                self.assertEqual(stat.S_IMODE(target.stat().st_mode), 0o640)

    def test_upstream_drift_fails_and_rolls_back_prior_patches(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            self.fixture(root)
            changed = root / 'lib/views/profiles/profiles.dart'
            changed.write_text(changed.read_text().replace('mFile.readAsBytesSync()', 'upstreamChangedRead()'))
            expected = {name: (root / name).read_bytes() for name in self.sources}
            manifest = root / '.web_patch_backup.json'
            with patch.multiple(prepare_web, FLCLASH_DIR=root, BACKUP_MANIFEST=manifest):
                with patch.object(prepare_web, '_apply_patches',
                                  side_effect=lambda backups, _: prepare_web.patch_async_file_consumers(backups)):
                    with self.assertRaisesRegex(RuntimeError, 'no longer matches upstream'):
                        prepare_web.apply_patches()
            self.assertEqual(expected, {name: (root / name).read_bytes() for name in self.sources})
            self.assertFalse(manifest.exists())


if __name__ == '__main__':
    unittest.main()
