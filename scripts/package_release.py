#!/usr/bin/env python3
"""Package Linux executables and deployment files; never include private settings."""

import argparse
import json
from pathlib import Path
import subprocess
import tarfile

ROOT = Path(__file__).resolve().parents[1]
DEPLOY_FILES = (
    (".build/connect-api", "bin/connect-api"),
    (".build/connect-migrate", "bin/connect-migrate"),
    (".env.example", ".env.example"),
    ("infra/nginx/connect-server.conf", "infra/nginx/connect-server.conf"),
    ("infra/nginx/connect-server.http.conf", "infra/nginx/connect-server.http.conf"),
    ("infra/systemd/connect-server.service", "infra/systemd/connect-server.service"),
    ("infra/systemd/connect-server.socket", "infra/systemd/connect-server.socket"),
    ("src/accounts/password-blocklist.LICENSE", "licenses/SecLists-LICENSE"),
    ("src/accounts/password-blocklist.json", "licenses/SecLists-provenance.json"),
    ("src/httpserver/swagger/LICENSE", "licenses/SwaggerUI-LICENSE"),
    ("src/httpserver/swagger/VERSION", "licenses/SwaggerUI-VERSION"),
    ("src/httpserver/swagger/swagger-ui-bundle.js.LICENSE.txt", "licenses/SwaggerUI-bundle-NOTICES.txt"),
    ("src/httpserver/swagger/swagger-ui-standalone-preset.js.LICENSE.txt", "licenses/SwaggerUI-preset-NOTICES.txt"),
)


def dependency_licenses(root, arch):
    import os
    env = dict(os.environ, GOOS="linux", GOARCH=arch, CGO_ENABLED="0")
    raw = subprocess.check_output(["go", "list", "-m", "-json", "all"], cwd=root, env=env, text=True)
    decoder = json.JSONDecoder()
    modules = []
    while raw.strip():
        value, offset = decoder.raw_decode(raw.lstrip())
        modules.append(value)
        raw = raw.lstrip()[offset:]
    result = []
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], cwd=root, env=env, text=True).strip())
    result.append((goroot / "LICENSE", "licenses/Go-LICENSE"))
    for module in modules:
        if module.get("Main") or not module.get("Dir"):
            continue
        name = module["Path"].replace("/", "--") + "@" + module["Version"]
        for path in Path(module["Dir"]).iterdir():
            if path.is_file() and path.name.upper().startswith(("LICENSE", "LICENCE", "NOTICE", "COPYING", "PATENTS")):
                result.append((path, "licenses/" + name + "--" + path.name))
    return result


def create_archive(root, arch, licenses):
    machine = {"amd64": 62, "arm64": 183}[arch]
    for name in ("connect-api", "connect-migrate"):
        with (root / ".build" / name).open("rb") as binary:
            header = binary.read(20)
        if header[:6] != b"\x7fELF\x02\x01" or int.from_bytes(header[18:20], "little") != machine:
            raise SystemExit("Build Linux binaries for the selected architecture with make release.")
    output = root / ".build" / f"connect-server-linux-{arch}.tar.gz"
    temporary = output.with_suffix(".tmp")
    def ownership(info):
        info.uid = info.gid = 0
        info.uname = info.gname = "root"
        info.mode = 0o755 if "/bin/" in info.name else 0o644
        return info
    try:
        with tarfile.open(temporary, "w:gz") as archive:
            for source, target in [(root / source, target) for source, target in DEPLOY_FILES] + licenses:
                archive.add(source, arcname="connect-server/" + target, recursive=False, filter=ownership)
        temporary.replace(output)
    finally:
        temporary.unlink(missing_ok=True)
    return output


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arch", choices=("amd64", "arm64"), required=True)
    args = parser.parse_args()
    output = create_archive(ROOT, args.arch, dependency_licenses(ROOT, args.arch))
    print("Release archive: " + str(output))


if __name__ == "__main__":
    main()
