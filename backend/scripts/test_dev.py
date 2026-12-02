"""Verify identical backend configuration loading in each environment."""

import contextlib
import io
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import dev


class EnvironmentTests(unittest.TestCase):
    def test_backend_only_config_works_in_both_environments(self):
        for app_env in ("development", "production"):
            with self.subTest(app_env=app_env), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                url = "postgres://app:synthetic-only@db.example.test/connect?sslmode=verify-full"
                (root / ".env").write_text(
                    f"# Backend\nAPP_ENV={app_env}\n"
                    f"DATABASE_URL={url}\nAPI_LISTEN_ADDR=127.0.0.1:8443\n"
                    "# TLS\nAPI_TLS_CERT_FILE=/certs/server.pem\nAPI_TLS_KEY_FILE=/certs/server.key\n"
                )
                with patch.object(dev, "ROOT", root), patch.dict(os.environ, {}, clear=True):
                    env = dev.load_environment()
                self.assertEqual(env["DATABASE_URL"], url)
                self.assertEqual(env["APP_ENV"], app_env)
                self.assertEqual(env["API_TLS_KEY_FILE"], "/certs/server.key")
                self.assertNotIn("POSTGRES_USER", env)

    def test_run_command_is_identical_without_compose_settings(self):
        for app_env in ("development", "production"):
            with self.subTest(app_env=app_env), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                url = "postgres://app:synthetic-only@db.example.test/connect?sslmode=verify-full"
                (root / ".env").write_text(f"APP_ENV={app_env}\nDATABASE_URL={url}\n")
                with patch.object(dev, "ROOT", root), patch.dict(os.environ, {}, clear=True):
                    with patch.object(dev.sys, "argv", ["dev.py", "run"]):
                        with patch.object(dev.os, "chdir"), patch.object(dev.os, "execvpe") as execute:
                            dev.main()
                command, args, env = execute.call_args.args
                self.assertEqual(command, "go")
                self.assertEqual(args, ["go", "run", "./cmd/api"])
                self.assertEqual(env["DATABASE_URL"], url)
                self.assertEqual(env["APP_ENV"], app_env)

    def test_process_environment_takes_precedence_and_needs_no_dotenv(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            url = "postgres://app:synthetic-only@db.example.test/connect?sslmode=verify-full"
            with patch.object(dev, "ROOT", root), patch.dict(os.environ, {"DATABASE_URL": url}, clear=True):
                self.assertEqual(dev.load_environment()["DATABASE_URL"], url)
            (root / ".env").write_text("DATABASE_URL=ignored-file-value\nAPP_ENV=development\n")
            with patch.object(dev, "ROOT", root), patch.dict(os.environ, {"DATABASE_URL": url, "APP_ENV": "production"}, clear=True):
                env = dev.load_environment()
            self.assertEqual(env["DATABASE_URL"], url)
            self.assertEqual(env["APP_ENV"], "production")

    def test_missing_url_fails_without_deriving_or_exposing_infra_passwords(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / ".env").write_text("POSTGRES_USER=app\nPOSTGRES_PASSWORD=synthetic-private-value\n")
            output = io.StringIO()
            with patch.object(dev, "ROOT", root), patch.dict(os.environ, {}, clear=True):
                with contextlib.redirect_stdout(output), contextlib.redirect_stderr(output):
                    with self.assertRaises(SystemExit) as raised:
                        dev.load_environment()
            self.assertEqual(str(raised.exception), "Set DATABASE_URL in .env or the process environment.")
            self.assertNotIn("synthetic-private-value", output.getvalue())

    def test_malformed_entry_does_not_expose_contents(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / ".env").write_text("synthetic-private-malformed-value\n")
            with patch.object(dev, "ROOT", root), patch.dict(os.environ, {}, clear=True):
                with self.assertRaises(SystemExit) as raised:
                    dev.load_environment()
            self.assertEqual(str(raised.exception), ".env must contain simple KEY=value entries.")


if __name__ == "__main__":
    unittest.main()
