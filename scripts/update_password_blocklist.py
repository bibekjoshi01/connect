#!/usr/bin/env python3
"""Refresh the offline password list from an explicitly pinned SecLists revision."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import unicodedata
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
SOURCE = "Passwords/Common-Credentials/xato-net-10-million-passwords-1000000.txt"
# Keep the project's original baseline when refreshing the upstream snapshot.
EXTRA = """passwordpassword
passwordpasswordpassword
password123456789
123456789012345
1234567890123456
12345678901234567890
qwertyuiopasdfgh
qwertyuiopasdfghjkl
iloveyouiloveyou
letmeinletmeinletmein
correct horse battery staple
connectconnectconnect
thisismypassword
this is my password
thisisasecretpassword
this is a password
welcome123456789
adminadminadmin
administrator123
password12345678
password1234567890
changemechangeme""".splitlines()


def download(url):
    request = urllib.request.Request(url, headers={"User-Agent": "Connect-password-blocklist"})
    with urllib.request.urlopen(request, timeout=60) as response:
        content = response.read(25 * 1024 * 1024 + 1)
    if len(content) > 25 * 1024 * 1024:
        raise SystemExit("Upstream file exceeds the expected size limit.")
    return content


def eligible(raw):
    try:
        text = unicodedata.normalize("NFC", raw.decode("utf-8"))
    except UnicodeError:
        return None
    if 15 <= len(text) <= 128 and len(text.encode("utf-8")) <= 512:
        return text
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--revision", required=True, help="Full 40-character upstream commit SHA")
    args = parser.parse_args()
    if not re.fullmatch(r"[0-9a-f]{40}", args.revision):
        parser.error("--revision must be a full lowercase commit SHA")
    base = "https://raw.githubusercontent.com/danielmiessler/SecLists/" + args.revision + "/"
    raw = download(base + SOURCE)
    license_text = download(base + "LICENSE")
    if b"MIT License" not in license_text:
        raise SystemExit("Unexpected upstream license; inspect it before importing.")
    words = {word for line in raw.split(b"\n") if (word := eligible(line.removesuffix(b"\r"))) is not None}
    source_count = len(words)
    words.update(word for value in EXTRA if (word := eligible(value.encode())) is not None)
    if source_count < 1000:
        raise SystemExit("Unexpectedly small source subset; existing files were not changed.")
    content = ("\n".join(sorted(words)) + "\n").encode("utf-8")
    target = ROOT / "src/accounts"
    metadata = {
        "upstream": "https://github.com/danielmiessler/SecLists",
        "revision": args.revision,
        "source_url": base + SOURCE,
        "source_sha256": hashlib.sha256(raw).hexdigest(),
        "source_eligible_entries": source_count,
        "entries": len(words),
        "sha256": hashlib.sha256(content).hexdigest(),
        "selection": "NFC-normalized UTF-8 passwords of 15–128 code points; Go applies NFC and lowercasing consistently at lookup.",
        "license": "password-blocklist.LICENSE",
    }
    (target / "common-passwords.txt").write_bytes(content)
    (target / "password-blocklist.LICENSE").write_bytes(license_text)
    (target / "password-blocklist.json").write_text(json.dumps(metadata, indent=2, ensure_ascii=False) + "\n")
    print(f"Imported {len(words)} eligible common-password entries; runtime remains fully offline.")


if __name__ == "__main__":
    main()
