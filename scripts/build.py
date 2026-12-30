#!/usr/bin/env python3
"""Reproducible staging on a development computer. No router access."""
import argparse
import base64
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parent.parent
CACHE = ROOT / ".cache"
QR_HASH = "dxLob7q65Xg2DvstYkRpkYtmKm2sPJ9oFhrhmudT1dZvNFFTlroai3AWSpLey/w5vMcLBXRgOJsbXpdN9HzU/A=="


def download(url, digest, algorithm="sha256"):
    assert url.startswith("https://")
    location = CACHE / digest.hex()
    if location.exists():
        raw = location.read_bytes()
    else:
        raw = subprocess.check_output(["curl", "--fail", "--silent", "--show-error",
                                       "--location", "--proto", "=https", "--proto-redir", "=https",
                                       "--max-time", "150", "--retry", "2", "--max-filesize", "67108864", url])
    if hashlib.new(algorithm, raw).digest() != digest:
        raise ValueError("Digest mismatch for " + url)
    if not location.exists():
        location.write_bytes(raw)
    return raw


def build(path, packages):
    web = path / "web"
    web.mkdir()
    for name in ("index.html", "style.css", "app.js"):
        shutil.copyfile(ROOT / "web" / name, web / name)
    qr = download("https://registry.npmjs.org/jsqr/-/jsqr-1.4.0.tgz",
                  base64.b64decode(QR_HASH), "sha512")
    with tarfile.open(fileobj=io.BytesIO(qr), mode="r:gz") as archive:
        for src, name in (("dist/jsQR.js", "jsQR.js"), ("LICENSE", "jsQR.LICENSE")):
            (web / name).write_bytes(archive.extractfile("package/" + src).read())
    for name in ["install", "enable", "disable", "refresh", "travel-uplink",
                 "route-quality", "guard.nft"]:
        shutil.copyfile(ROOT / "router" / name, path / name)
    for folder, binary in (("panel", "routes"), ("uplink", "uplink-watch")):
        work = ROOT / folder
        subprocess.run(["go", "test", "./..."], cwd=work, check=True)
        subprocess.run(["go", "vet", "./..."], cwd=work, check=True)
        subprocess.run(["go", "build", "-buildvcs=false", "-trimpath", "-ldflags=-s -w",
                        "-o", str(path / binary), "."], cwd=work, check=True,
                       env=dict(os.environ, GOOS="linux", GOARCH="arm64", CGO_ENABLED="0"))
    module = Path(subprocess.check_output(["go", "list", "-m", "-f", "{{.Dir}}", "gopkg.in/yaml.v3"],
                                           cwd=ROOT / "panel", text=True).strip())
    goroot = Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())
    for name in ("LICENSE", "NOTICE"):
        shutil.copyfile(module / name, web / ("yaml." + name))
    for candidate in (goroot / "LICENSE", goroot.parent / "LICENSE"):
        if candidate.is_file() and b"Go Authors" in candidate.read_bytes():
            shutil.copyfile(candidate, web / "go.LICENSE")
            break
    else:
        raise RuntimeError("Go license not found. Use a complete Go distribution.")
    shutil.copyfile(ROOT / "LICENSE", web / "routes.LICENSE")
    if packages:
        (path / "packages").mkdir()
        release = download(
            "https://github.com/nikkinikki-org/OpenWrt-nikki/releases/download/v1.27.0/nikki_aarch64_cortex-a53-openwrt-24.10.tar.gz",
            bytes.fromhex("bd0984787f890991e744df6955c96a552c939e9bfe64f4b910561b1fddfa495f"))
        for package in json.loads((ROOT / "packages.lock.json").read_text()):
            url = package["url"]
            print("Checking", package["name"], flush=True)
            name = url.rsplit("/", 1)[-1]
            if not name.endswith(".ipk"):
                raise ValueError("Unexpected package type")
            if url.startswith("https://nikkinikki.pages.dev/"):
                with tarfile.open(fileobj=io.BytesIO(release), mode="r:gz") as ar:
                    raw = ar.extractfile("./" + name).read()
                if hashlib.sha256(raw).hexdigest() != package["sha256"]:
                    raise ValueError("Unexpected file inside pinned release")
            else:
                raw = download(url, bytes.fromhex(package["sha256"]))
            (path / "packages" / name).write_bytes(raw)
    manifest = ""
    for f in sorted(path.rglob("*")):
        if f.is_file():
            manifest += hashlib.sha256(f.read_bytes()).hexdigest() + "  " + str(f.relative_to(path)) + "\n"
    (path / "SHA256SUMS").write_text(manifest)
    dest = ROOT / ("cudy-routes-full.tar.gz" if packages else "cudy-routes.tar.gz")
    with dest.open("wb") as file, gzip.GzipFile(filename="", fileobj=file, mode="wb", mtime=0) as stream, tarfile.open(fileobj=stream, mode="w", format=tarfile.USTAR_FORMAT) as archive:
        for f in sorted(path.rglob("*")):
            if f.is_file():
                info = tarfile.TarInfo(str(f.relative_to(path)))
                info.size = f.stat().st_size
                info.mode = 0o600
                with f.open("rb") as source:
                    archive.addfile(info, source)
    print(hashlib.sha256(dest.read_bytes()).hexdigest(), dest.name)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--packages", action="store_true", help="include the pinned packages for a fresh router")
    os.umask(0o077)
    CACHE.mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        build(Path(tmp), parser.parse_args().packages)
