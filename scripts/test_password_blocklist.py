"""Keep password-list refreshes offline-testable and preserve snapshots on failure."""

from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import update_password_blocklist as updater


class PasswordBlocklistTests(unittest.TestCase):
    def test_normalization_preserves_supported_password_content(self):
        self.assertEqual(updater.eligible("cafe\u0301 under purple skies".encode()), "café under purple skies")
        self.assertEqual(updater.eligible(b"  preserved spaces  "), "  preserved spaces  ")
        for value in (b"short", b"a" * 129, b"\xff" * 20):
            self.assertIsNone(updater.eligible(value))

    def test_unexpected_source_does_not_replace_existing_snapshot(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            folder = root / "src/accounts"
            folder.mkdir(parents=True)
            target = folder / "common-passwords.txt"
            target.write_text("existing-snapshot\n")
            with patch.object(updater, "ROOT", root), patch.object(updater, "download", side_effect=lambda url: b"MIT License" if url.endswith("LICENSE") else b"unexpected-small-list\n"):
                with patch("sys.argv", ["update_password_blocklist.py", "--revision", "0" * 40]):
                    with self.assertRaises(SystemExit):
                        updater.main()
            self.assertEqual(target.read_text(), "existing-snapshot\n")
            self.assertFalse((folder / "password-blocklist.json").exists())


if __name__ == "__main__":
    unittest.main()
