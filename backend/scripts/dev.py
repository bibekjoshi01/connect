#!/usr/bin/env python3
"""Go commands with shared environment loading; never print credentials."""

import os
from pathlib import Path
import sys
from urllib.parse import urlsplit

BACKEND = Path(__file__).resolve().parents[1]
ROOT = BACKEND.parent


def load_environment(required="DATABASE_URL"):
    env = dict(os.environ)
    path = ROOT / ".env"
    if path.is_file():
        for line in path.read_text().splitlines():
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            key, separator, value = line.partition("=")
            if not separator:
                raise SystemExit(".env must contain simple KEY=value entries.")
            key = key.strip()
            if key in ("API_LISTEN_ADDR", "APP_ENV", "DATABASE_URL", "TEST_DATABASE_URL") or key.startswith(("DB_", "API_TLS_")):
                env.setdefault(key, value.strip())
    if not env.get(required):
        raise SystemExit(f"Set {required} in .env or the process environment.")
    env.setdefault("APP_ENV", "development")
    return env


def initialize_environment():
    path = ROOT / ".env"
    if path.exists():
        print("Preserved existing .env.")
        return
    with open(path, "x", opener=lambda p, f: os.open(p, f, 0o600)) as output:
        output.write((ROOT / ".env.example").read_text())
    print("Created .env; configure your PostgreSQL URL and TLS paths.")


def database_target(raw):
    try:
        parsed = urlsplit(raw)
        if parsed.scheme not in ("postgres", "postgresql") or not parsed.hostname or not parsed.username:
            raise ValueError
        host = parsed.hostname.lower()
        if host in ("localhost", "127.0.0.1", "::1"):
            host = "loopback"
        return host, parsed.port or 5432, parsed.path
    except ValueError:
        raise SystemExit("Database URL is invalid; no connection details printed.") from None


def integration_environment():
    env = load_environment("TEST_DATABASE_URL")
    target = database_target(env["TEST_DATABASE_URL"])
    if target[0] != "loopback" or target[2] != "/connect_test":
        raise SystemExit("TEST_DATABASE_URL must name a local connect_test database.")
    if env.get("DATABASE_URL") and database_target(env["DATABASE_URL"]) == target:
        raise SystemExit("TEST_DATABASE_URL must use a different database from DATABASE_URL.")
    env["APP_ENV"] = "test"
    return env


def main():
    usage = "Usage: dev.py env|run|migrate up|down|status|integration"
    if len(sys.argv) < 2:
        raise SystemExit(usage)
    action = sys.argv[1]
    if action not in ("env", "run", "migrate", "integration"):
        raise SystemExit(usage)
    if action == "migrate" and sys.argv[2:] not in (["up"], ["down"], ["status"]):
        raise SystemExit(usage)
    if action != "migrate" and len(sys.argv) != 2:
        raise SystemExit(usage)
    if action == "env":
        initialize_environment()
        return
    if action == "integration":
        env = integration_environment()
        args = ["go", "test", "-tags=integration", "-race", "-count=1", "-timeout=90s"]
        if env.get("TEST_RUN"):
            args += ["-run", env["TEST_RUN"]]
        args += ["./tests/integration"]
    else:
        env = load_environment()
        args = ["go", "run", "./cmd/api"] if action == "run" else ["go", "run", "./cmd/migrate", sys.argv[2]]
    os.chdir(BACKEND)
    os.execvpe("go", args, env)


if __name__ == "__main__":
    main()
