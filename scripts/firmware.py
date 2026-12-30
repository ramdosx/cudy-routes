#!/usr/bin/env python3
"""Download pinned reference files. This script cannot flash a router."""
import hashlib
import io
import json
import os
import zipfile
from pathlib import Path
from build import CACHE, ROOT, download

LOCK = json.loads((ROOT / "firmware.lock.json").read_text())
IMAGES = ROOT / "images"


def verify(stage):
    item = LOCK[stage]
    f = IMAGES / stage / item["target"]
    if hashlib.sha256(f.read_bytes()).hexdigest() != item.get("image_sha256", item["sha256"]):
        raise ValueError("Unexpected " + stage + " image")
    return f


def prepare(stage):
    item = LOCK[stage]
    b = download(item["url"], bytes.fromhex(item["sha256"]))
    if "member" in item:
        with zipfile.ZipFile(io.BytesIO(b)) as archive:
            members = [i for i in archive.infolist() if Path(i.filename).name == item["member"]]
            if len(members) != 1 or members[0].file_size > 64 * 1024**2:
                raise ValueError("Unexpected firmware archive")
            b = archive.read(members[0])
        if hashlib.sha256(b).hexdigest() != item["image_sha256"]:
            raise ValueError("Bad image digest")
    folder = IMAGES / stage
    folder.mkdir(parents=True, exist_ok=True)
    (folder / item["target"]).write_bytes(b)
    print("Verified", verify(stage).relative_to(ROOT), flush=True)


if __name__ == "__main__":
    os.umask(0o077)
    CACHE.mkdir(exist_ok=True)
    for name in ("recovery", "transition", "supa"):
        prepare(name)
    print("Digests match. Confirm hardware and flash revision separately before use.")
