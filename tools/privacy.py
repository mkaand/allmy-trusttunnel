"""Scan a source snapshot and its generated public assets without disclosing matches."""
from pathlib import Path
import ipaddress
import re
import sys

allowed = [
    ipaddress.ip_network(x) for x in (
        "192.0.2.0/24", "198.51.100.0/24", "2001:db8::/32", "127.0.0.0/8",
    )
]
sensitive = re.compile(
    rb"-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|"
    rb"(?:gh[pousr]_|github_pat_)[a-zA-Z0-9_]{24,}|"
    rb"tt://\?[a-zA-Z0-9_-]{20,}|"
    rb"[\w.+-]+@[\w-]+\.[A-Za-z]{2,}\b|"
    rb"/(?:home|root|Users)/[a-zA-Z0-9._-]+|"
    rb"(?:https?://)?[a-z0-9-]+\.cloudflareaccess\.com\b",
    re.I,
)
address = re.compile(rb"(?<![\d.])(?:\d{1,3}\.){3}\d{1,3}(?![\d.])")
bad = set()
count = 0
for item in Path(".").rglob("*"):
    if {".git", "node_modules", "__pycache__"}.intersection(item.parts):
        continue
    if item.is_symlink():
        bad.add(item)
        continue
    if not item.is_file():
        continue
    count += 1
    if (item.suffix in {".sqlite", ".db", ".pem", ".key", ".toml", ".log", ".zip"}
        or item.name.startswith(".env") or item.name == "output.txt"
        or {"instance", "vault"}.intersection(item.parts)):
        bad.add(item)
    data = item.read_bytes()
    if sensitive.search(data):
        bad.add(item)
    if item.suffix not in (".png", ".sum") and item.name != "package-lock.json":
        for candidate in address.findall(data):
            try:
                ip = ipaddress.ip_address(candidate.decode())
            except ValueError:
                continue
            if not ip.is_unspecified and not any(ip in block for block in allowed):
                bad.add(item)
for item in sorted(bad):
    print("Review required", item)
print(count, "files scanned")
sys.exit(bool(bad))
