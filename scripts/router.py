#!/usr/bin/env python3
"""SSH helper for a directly attached TR3000-256 v1. Never writes raw flash."""
import argparse
import hashlib
import ipaddress
import sys
import os
import re
import shlex
import subprocess
from pathlib import Path
from firmware import ROOT, verify

BOARD = "cudy,tr3000-256mb-v1"
SIZES = [("BL2", 0x100000), ("u-boot-env", 0x80000), ("Factory", 0x200000),
         ("bdinfo", 0x40000), ("FIP", 0x200000), ("ubi", 0xe600000)]
WORK = Path.home() / ".cudy-routes-private"


def ensure(condition, message):
    if not condition:
        raise SystemExit(message)


def private_host(value):
    try:
        a = ipaddress.IPv4Address(value)
    except ValueError:
        raise SystemExit("Specify a private IPv4 address")
    if not any(a in ipaddress.ip_network(n) for n in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")):
        raise SystemExit("Only RFC 1918 router addresses are accepted")
    return str(a)


def find_gateway(interface):
    ensure(re.fullmatch(r"[A-Za-z0-9_.:-]+", interface) and not interface.startswith("-"),
           "Invalid interface")
    if sys.platform == "darwin":
        ip = subprocess.check_output(["/usr/sbin/ipconfig", "getoption", interface, "router"], text=True).strip()
    elif sys.platform.startswith("linux"):
        routes = subprocess.check_output(["ip", "-4", "route", "show", "default", "dev", interface], text=True)
        found = re.findall(r"^default via ([0-9.]+) ", routes, re.M)
        ensure(len(found) == 1, "Expected one gateway for the specified interface")
        ip = found[0]
    else:
        raise SystemExit("Pass --host with the verified wired gateway")
    return private_host(ip)


def ssh(command, data=None, stream=None):
    # Dedicated host records avoid silently replacing trust for another router.
    options = ["ssh", "-T", "-o", "ConnectTimeout=8", "-o", "StrictHostKeyChecking=ask",
               "-o", "UserKnownHostsFile=" + str(WORK / ("known_hosts-" + stage)),
               "-o", "ControlMaster=auto", "-o", "ControlPersist=90",
               "-o", "ControlPath=" + str(WORK / ("ssh-" + stage + "-%h")), "root@" + address]
    result = subprocess.run(options + ["set -eu; umask 077; " + command], input=data,
                            stdout=stream or subprocess.PIPE, check=True)
    return result.stdout


def inspect():
    board = ssh("cat /tmp/sysinfo/board_name").decode().strip()
    ensure(board == BOARD, "Unsupported or unidentified board. Stop.")
    layout = ssh("cat /proc/mtd")
    entries = re.findall(r'^mtd(\d+): ([0-9a-f]+) [0-9a-f]+ "([^"]+)"$', layout.decode(), re.M)
    ensure([(int(n), name.lower(), int(size, 16)) for n, size, name in entries] ==
           [(i, name.lower(), size) for i, (name, size) in enumerate(SIZES)],
           "Unexpected MTD layout. Stop.")
    if stage == "supa":
        live = ssh('ubus call network.interface.lan status | jsonfilter -e \'@["ipv4-address"][0].address\'').decode().strip()
        ensure(live == address, "SSH target differs from the LAN address")
        ensure(ssh("cat /etc/supacudy_version").strip() == b"0.5.0-r1", "Wrong Supa version")
    else:
        ensure(ssh('test ! -f /etc/supacudy_version; . /etc/openwrt_release; echo "$DISTRIB_RELEASE"')
               .strip().startswith(b"23.05"), "Expected intermediate OpenWrt 23.05")
    print("Board and six partition sizes verified")
    return layout


def backup():
    layout = inspect()
    directory = WORK / "mtd"
    directory.mkdir(exist_ok=False)
    (directory / "layout.txt").write_bytes(layout)
    checks = []
    for i, (name, size) in enumerate(SIZES):
        file = directory / ("mtd%d.bin" % i)
        with file.open("xb") as dst:
            ssh("cat /dev/mtd%d" % i, stream=dst)
        ensure(file.stat().st_size == size, "Incomplete " + name)
        digest = hashlib.sha256(file.read_bytes()).hexdigest()
        ensure(ssh("sha256sum /dev/mtd%d" % i).decode().split()[0] == digest, "Mismatch in " + name)
        checks.append(digest + "  " + file.name)
        print("Verified", name)
    (directory / "SHA256SUMS").write_text("\n".join(checks) + "\n")


def validate():
    layout = inspect()
    directory = WORK / "mtd"
    ensure((directory / "layout.txt").read_bytes() == layout, "MTD layout changed")
    checks = (directory / "SHA256SUMS").read_text().splitlines()
    ensure(len(checks) == 6, "Expected six backups")
    for i, line in enumerate(checks):
        path = directory / ("mtd%d.bin" % i)
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        ensure(line == digest + "  " + path.name, "Backup changed")
        if i in [2, 3]:
            ensure(ssh("sha256sum /dev/mtd%d" % i).decode().split()[0] == digest,
                   "Backup belongs to another unit")
    verify("recovery")
    image = verify("supa").read_bytes()
    remote = "/tmp/cudy-routes-supa.bin"
    ssh("test ! -e " + remote + "; cat >" + remote, data=image)
    try:
        ensure(ssh("sha256sum " + remote).decode().split()[0] == hashlib.sha256(image).hexdigest(),
               "Image upload mismatch")
        ssh("sysupgrade -T " + remote)
    finally:
        ssh("rm -f " + remote)
    print("Supa image accepted by sysupgrade -T. No firmware written.")


def install(mode, panel_only):
    inspect()
    bundle = ROOT / ("cudy-routes.tar.gz" if panel_only else "cudy-routes-full.tar.gz")
    raw = bundle.read_bytes()
    folder = ssh("mktemp -d /tmp/routes.XXXXXX").decode().strip()
    ensure(re.fullmatch(r"/tmp/routes\.[A-Za-z0-9]{6}", folder), "Unexpected staging path")
    try:
        ssh("cat >" + folder + "/bundle.tgz", data=raw)
        digest = ssh("sha256sum " + folder + "/bundle.tgz").decode().split()[0]
        ensure(digest == hashlib.sha256(raw).hexdigest(), "Bundle upload mismatch")
        if mode == "install":
            file = WORK / "before-install.tar.gz"
            with file.open("xb") as dst:
                ssh("sysupgrade -b -", stream=dst)
            import tarfile
            with tarfile.open(file) as ar:
                names = [f.name.lstrip("./") for f in ar]
                ensure(all("etc/config/" + name in names for name in ["network", "wireless", "firewall", "dhcp"]),
                       "Incomplete configuration backup")
        result = ssh("cd " + shlex.quote(folder) + "; tar xzf bundle.tgz; sh install " + mode)
        print(result.decode().strip())
    finally:
        ssh("rm -rf " + shlex.quote(folder))


def status():
    inspect()
    ssh("""test ! -e /etc/routes/pending
test -s /etc/routes/providers.json
test -e /var/run/nikki/hijacked.flag
pidof mihomo >/dev/null
nft list chain inet fw4 travel_forward | grep -q drop
nft list chain inet nikki lan_redirect >/dev/null
/etc/init.d/travel-uplink running
/etc/init.d/route-quality running
grep -q '# cudy-routes$' /etc/crontabs/root
test "$(uci get nikki.mixin.api_listen)" = 127.0.0.1:9090
curl -fsS --max-time 12 -x http://127.0.0.1:17890 https://www.gstatic.com/generate_204 -o /dev/null""")
    print("Router services, forwarding guard and proxy request OK. Check LAN clients separately.")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["backup", "validate-supa", "check", "install", "status"])
    parser.add_argument("--panel-only", action="store_true")
    target = parser.add_mutually_exclusive_group(required=True)
    target.add_argument("--interface", help="Direct wired interface to the router, e.g. en5 or eth0")
    target.add_argument("--host", help="Verified LAN IPv4 address for this stage")
    options = parser.parse_args()
    WORK.mkdir(exist_ok=True, mode=0o700)
    ensure(not WORK.is_symlink() and WORK.stat().st_mode & 0o077 == 0 and WORK.stat().st_uid == os.getuid(),
           "Unsafe private working directory")
    stage = "transition" if options.command in ("backup", "validate-supa") else "supa"
    address = private_host(options.host) if options.host else find_gateway(options.interface)
    print("Checking target for", stage, address, flush=True)
    if options.command == "backup":
        backup()
    elif options.command == "validate-supa":
        validate()
    elif options.command == "status":
        status()
    else:
        install(options.command, options.panel_only)
