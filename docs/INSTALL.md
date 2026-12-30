# From a new router to Cudy Routes

Use this on a dedicated Cudy TR3000-256 **v1 with 256 MB NAND**. The reference device was marked **EAEU 1.0** and ran factory **R103 2.4.21**. Expect several address changes and temporary loss of connectivity. Read [recovery](RECOVERY.md) before changing firmware.

| Current system | Next step | Management address |
| --- | --- | --- |
| Original Cudy | 1 | Use the wired DHCP gateway, often `192.168.10.1` |
| Cudy intermediate OpenWrt 23.05 | 4 after preparing the files | Current gateway, often `192.168.1.1` |
| Clean Supa Cudy 0.5.0 | 6 after building the bundle | Current wired DHCP gateway |
| Working Routes panel | [Manage a profile](USAGE.md) | `https://<router-ip>/routes/` |

## Find your router address

The normal setup uses a **direct cable from the computer to the Cudy LAN 1G port**. A USB Ethernet adapter works if your computer has no network socket. No second router is required. Leave WAN disconnected while flashing. Keep the agent online on a separate interface if necessary.

On macOS, run `networksetup -listallhardwareports` and match the wired adapter to its device name. On Linux, use `ip -br link`. Choose the relevant example and replace the interface name with yours.

```sh
# macOS example
export LAN_IF=en5
ipconfig getoption "$LAN_IF" router

# Linux example
export LAN_IF=eth0
ip -4 route show default dev "$LAN_IF"
```

The gateway for that adapter is the candidate management IP. Check that it opens the correct device. On Windows, `ipconfig` shows the Ethernet Default Gateway. Use macOS or Linux for the Python SSH workflow. A computer using a separate Wi-Fi connection for internet may have an entirely different system default gateway.

Use `https://<router-ip>/routes/` with the verified current address. For example, `192.168.200.1` was the address on the reference device. Yours may be different. Renew the lease and recheck after **every** firmware stage. The helpers can either read a specified interface or accept a verified address, for example `--host 10.42.9.254` in place of `--interface "$LAN_IF"`. Both routes require a private IPv4 address. The panel supports one bridged LAN inside RFC 1918 with a contiguous prefix between /8 and /30. Changing the LAN after activation requires a planned migration.

## 1. Identify the hardware and prepare the host

- Read the underside label and packaging. Verify **TR3000-256**, v1.0 and 256 MB flash. RAM capacity is a separate specification. Do not use this kit for a TR3000 with 128 MB flash, a GL.iNet model or another revision.
- Use a stable USB-C supply suitable for the router, a working Ethernet adapter, a cable and a computer with macOS or Linux. Allow at least 2 GB of free storage plus an independent protected backup destination. Keep online instructions and the agent available over a separate connection.
- Read [Cudy's flash advisory](https://www.cudy.com/blogs/faq/openwrt-software-download) and [the model download page](https://www.cudy.com/pages/download-center/tr3000-256mb-1-0). Some later production runs use F50L1G41LC flash. An older intermediate image can fail to boot even if the final OpenWrt version supports that flash. The pinned intermediate file was used on the reference unit. Confirm compatibility for the actual flash, batch, firmware family and revision. Ask Cudy privately if there is any doubt. Stop if the indicated file differs from the pinned image. Avoid guessing from a serial prefix.
- Export the factory configuration in the Cudy web interface. Store it privately off the router. Review mesh membership, ISP settings and any configuration you need to recreate. Do not upgrade factory firmware just to match the reference.

## 2. Build and download before disconnecting anything

Install Git, Go 1.23+, Python 3.9+, curl and OpenSSH. Keep the same working directory for all steps.

```sh
git clone https://github.com/ramdosx/cudy-routes.git
cd cudy-routes
git rev-parse HEAD
python3 scripts/build.py --packages
python3 scripts/firmware.py
```

The first script builds `cudy-routes-full.tar.gz` locally, with Nikki, Mihomo, dependencies, the panel and services. The second verifies the pinned firmware archive and image digests from [firmware.lock.json](../firmware.lock.json). It performs no flash writes. A checksum confirms file identity. It cannot establish board compatibility.

| Local folder | Used for |
| --- | --- |
| `images/recovery/` | Contains only `recovery.bin` for the stock bootloader recovery procedure |
| `images/transition/` | Cudy's signed intermediate image for the factory browser upgrade |
| `images/supa/` | Supa Cudy v0.5.0 sysupgrade image for intermediate OpenWrt |

Ensure the TFTP server can bind to the wired interface and serve only the recovery directory. Keep it stopped outside recovery. Read the [upstream flashing guide](https://github.com/supacode-org/supa-cudy/blob/main/docs/hardware/flashing-tr3000.md) and [official recovery instructions](https://www.cudy.com/blogs/faq/how-to-recovery-the-cudy-router-from-openwrt-firmware-to-cudy-official-firmware).

## 3. Install the intermediate OpenWrt image

1. Connect the computer directly to **LAN 1G**. Leave **WAN 2.5G** empty. Use automatic DHCP. Confirm that the wired gateway opens the correct factory panel. If another network has the same address range, isolate it first.
2. Sign in locally. Find the firmware upgrade page and select the **extracted** `cudy_tr3000-256mb-v1-sysupgrade.bin` under `images/transition/`. Check the exact filename, model, digest and compatibility decision again.
3. Confirm stable power, backup and explicit permission to flash. Submit once. Leave power connected while the router writes flash and reboots. Ignore the old page's stale progress indicator. Allow several minutes.
4. Renew the wired DHCP lease. Confirm that the gateway now leads to OpenWrt LuCI at the newly issued gateway (often `http://192.168.1.1/`). Wi-Fi may be off. Set a temporary strong root password on the isolated connection. Check the SSH host key. If this stage fails, follow the recovery guide.

## 4. Preserve the device-specific partitions

Run the helper from the checkout on the **computer**. It checks the board name, intermediate release and exact partition layout. It streams each partition over SSH to local storage, compares its length and SHA-256 with a separate read on the router, and records six results. Keep the device idle.

```sh
python3 scripts/router.py backup --interface "$LAN_IF"
```

The protected directory `~/.cudy-routes-private/mtd/` must contain BL2, u-boot-env, Factory, bdinfo, FIP and ubi as `mtd0.bin` through `mtd5.bin`. Factory and bdinfo contain unit-specific data. Copy the **whole** directory to a second protected volume. Validate the second copy from inside that directory with `shasum -a 256 -c SHA256SUMS` or `sha256sum -c SHA256SUMS`. Expect six successes. Keep all backups outside Git. The helper refuses to overwrite previous backups.

## 5. Install Supa Cudy

```sh
python3 scripts/router.py validate-supa --interface "$LAN_IF"
```

This checks backup integrity, compares two device-specific partitions, uploads a temporary copy of the Supa image and runs `sysupgrade -T`. It then removes the temporary copy. A failure is a stop condition. Never use a force option.

1. Open LuCI on the verified intermediate gateway. Choose **System → Backup / Flash Firmware → Flash image**.
2. Choose the verified file under `images/supa/` ending in `cudy_tr3000-256mb-v1-squashfs-sysupgrade.bin`. Review the image test. **Clear Keep settings** so the new system starts with its own defaults.
3. Obtain explicit confirmation for this second write. Submit once, leave power on and wait several minutes. Renew Ethernet DHCP and open the newly assigned gateway.
4. The first boot can expose an open wireless network. Keep the router in a controlled setting. Complete the Supa Cudy wizard immediately, set the correct regulatory region, choose separate strong admin and wireless passwords, and secure both bands. Use the [upstream instructions](https://github.com/supacode-org/supa-cudy#readme) for the initial sign-in.

## 6. Connect the upstream and install Nikki and the panel

Use DHCP on the computer. Choose the desired private LAN address and mask **before** activating Routes. Renew DHCP and verify the gateway again if you change either. Keep WAN administration disabled. Confirm the web interface and SSH host identity on this link. Use the Internet page in Supa Cudy to set up Ethernet DHCP, your ISP's PPPoE credentials, or a Wi-Fi uplink. Check the clock and ordinary HTTPS. Avoid overlapping LAN and upstream subnets. Leave your other clients on their original network until the setup is verified.

```sh
python3 scripts/router.py check --interface "$LAN_IF"
python3 scripts/router.py install --interface "$LAN_IF"
```

The first command verifies a freshly uploaded bundle, target, free space, kernel ABI, existing paths and package plan. Review the output and obtain the owner's consent before running the second command. It backs up the current OpenWrt settings to `~/.cudy-routes-private/before-install.tar.gz`, installs the packages, and stages the web panel. Firmware stays in place. If any package fails, inspect the state before retrying.

If the exact pinned Nikki and Mihomo versions are already installed, disabled and unused, use `python3 scripts/build.py` and pass `--panel-only` to both `check` and `install`. Never use this shortcut on an existing custom profile. This release targets a clean installation.

## 7. Add your private subscription

1. Open `https://<router-ip>/routes/` from the same trusted DHCP client. The router may use a self-signed certificate. Verify its identity on the isolated LAN before entering credentials. Never enable remote administration to work around a login issue.
2. Sign in with the router administrator password. Enter a profile name. Paste the provider's personal HTTPS subscription link or load a QR image. A camera button is available on supported phones. Use **Check** to preview the detected servers. See [accepted formats](USAGE.md#subscription-compatibility).
3. Review skipped nodes, choose the main server and confirm activation. The panel tests that server using a separate loopback-only Mihomo process. Successful activation reserves the current client's IP, writes a local policy, installs firewall rules and starts Nikki and both monitors. Connectivity may pause.
4. Sign in again if prompted. If initialization fails, check the local state before retrying. After an unexpected interruption, read [recovery](RECOVERY.md). Never send a subscription URL to an assistant or online QR decoder.

## 8. Acceptance checklist

```sh
python3 scripts/router.py status --interface "$LAN_IF"
```

- Verify an ordinary HTTPS page and the expected exit country on a **real LAN device**. A router-side health request alone cannot prove client routing.
- Rename that device, reload and check the saved name. Connect a second device and verify its default rule mode.
- Try a harmless domain override, then a per-device override for the same domain. Check that the personal choice wins. Revert the test.
- Save a spare profile if you have one. Confirm the active profile has not changed. Test a switch and return only when disruption is acceptable.
- With permission, test Ethernet, an upstream Wi-Fi network or phone hotspot, then Ethernet again. Confirm a new HTTPS connection through the expected VPN after each transition. Check the direct mode independently if used.
- Keep the recovery materials offline. Arrange a controlled restart later and verify the same choices and rules after boot. Leave any untested cases in the acceptance report.
