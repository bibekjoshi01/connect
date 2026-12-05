"""Release archives must not contain private environment files or keys."""

from pathlib import Path
import tarfile
import tempfile
import unittest

import package_release


class ReleaseTests(unittest.TestCase):
    def test_packaged_public_assets_exist_in_checkout(self):
        for source, _ in package_release.DEPLOY_FILES:
            if not source.startswith(".build/"):
                self.assertTrue((package_release.ROOT / source).is_file(), source)

    def test_archive_is_allowlisted_and_contains_linux_executables(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for source, _ in package_release.DEPLOY_FILES:
                path = root / source
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("public deployment fixture")
            header = bytearray(20)
            header[:6] = b"\x7fELF\x02\x01"
            header[18:20] = (62).to_bytes(2, "little")
            for name in ("connect-api", "connect-migrate"):
                (root / ".build" / name).write_bytes(header)
            (root / ".env").write_text("PRIVATE_VALUE=must-not-ship")
            (root / "private.key").write_text("must-not-ship")
            output = package_release.create_archive(root, "amd64", [])
            with tarfile.open(output) as archive:
                names = archive.getnames()
                self.assertEqual(set(names), {"connect-server/" + target for _, target in package_release.DEPLOY_FILES})
                self.assertNotIn("connect-server/.env", names)
                for entry in archive:
                    self.assertEqual(entry.uid, 0)
                    self.assertEqual(entry.mode, 0o755 if "/bin/" in entry.name else 0o644)

    def test_non_linux_or_wrong_architecture_build_is_rejected(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / ".build").mkdir()
            for name in ("connect-api", "connect-migrate"):
                (root / ".build" / name).write_bytes(b"Mac build must not ship")
            with self.assertRaises(SystemExit):
                package_release.create_archive(root, "amd64", [])


if __name__ == "__main__":
    unittest.main()
