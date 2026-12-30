#!/usr/bin/env python3
"""Offline release checks, apart from the Go module cache."""
import json
import os
from pathlib import Path
import re
import subprocess as sp
import sys

ROOT = Path(__file__).resolve().parent.parent
os.chdir(ROOT)
tracked = sp.check_output(["git", "ls-files", "-z"]).decode().strip("\0").split("\0")
if not tracked or not tracked[0]:
    raise SystemExit("Run from a Git checkout")
for name in tracked:
    f = Path(name)
    if f.is_symlink() or f.stat().st_size > 512000 or f.suffix.lower() in {
            ".zip", ".gz", ".ipk", ".pem", ".key", ".bin", ".env", ".log", ".yaml", ".tgz"}:
        raise SystemExit("Unexpected release file " + name)
    data = f.read_text()
    if re.search(r"(?i)-----BEGIN [A-Z ]*PRIVATE KEY|gh[pousr]_[A-Za-z0-9]{30,}|/User[s]/[^/]+/|S\d{16}", data):
        raise SystemExit("Check private information in " + name)
    if f.suffix == ".md":
        if re.search(r"[\u0400-\u04ff]", data):
            raise SystemExit("Documentation must be in English")
        for ref in re.findall(r"\]\(([^)]+)\)", data):
            if "://" not in ref and not (f.parent / ref.split("#")[0]).exists():
                raise SystemExit("Broken documentation link " + ref)
    if f.suffix == ".json":
        json.loads(data)
    if f.suffix == ".py":
        compile(data, name, "exec")
    if name.startswith("router/") and f.suffix != ".nft":
        sp.run(["sh", "-n", name], check=True)
sp.run(["node", "--check", "web/app.js"], check=True)
for folder in ("panel", "uplink"):
    for cmd in (["go", "test", "-count=1", "./..."], ["go", "vet", "./..."]):
        sp.run(cmd, cwd=folder, check=True)
print("Checked", len(tracked), "tracked files")
