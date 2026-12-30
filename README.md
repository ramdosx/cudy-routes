# Cudy Routes

Choose a VPN server for each device on a Cudy TR3000-256. Give a laptop its own rules, send a TV through a different country, or let a game console connect directly. Your settings live on the router and keep working when you close the browser.

**[Start from a sealed box](docs/INSTALL.md) · [Give this prompt to your AI assistant](AI-SETUP.md) · [Use the panel](docs/USAGE.md) · [Recover a router](docs/RECOVERY.md)**

## Can I use my router?

| Item | Reference setup |
| --- | --- |
| Router | **Cudy TR3000-256**, hardware **EAEU 1.0**, R103 firmware family |
| Flash and memory | **256 MB NAND**, 512 MB RAM |
| OpenWrt board | `cudy,tr3000-256mb-v1`, MediaTek Filogic, ARM64 |
| Starting point on the reference unit | Factory 2.4.21, then the Cudy intermediate OpenWrt 23.05 image |
| Target | [Supa Cudy 0.5.0](https://github.com/supacode-org/supa-cudy/releases/tag/v0.5.0), OpenWrt 24.10.8 |
| Routing software | [Nikki 1.27.0 release](https://github.com/nikkinikki-org/OpenWrt-nikki/releases/tag/v1.27.0), Mihomo 1.19.35 |
| Local address | `https://<router-ip>/routes/` using the actual LAN gateway |
| Interface | Russian UI with an English [control guide](docs/USAGE.md) |

**Stop if you have the 128 MB version, GL-MT3000, or a different board.** Cudy reports a flash change affecting some production batches. Confirm the correct intermediate image for your specific unit before writing anything. A matching case, retail name or checksum alone is insufficient. See [Cudy's hardware warning](https://www.cudy.com/blogs/faq/openwrt-software-download).

## Which IP address should I use?

Connect the computer directly to **LAN 1G** on the Cudy. A built-in Ethernet port or a USB Ethernet adapter works. No second router is required. Read the gateway from this wired connection again after each firmware change. For example, a gateway of `192.168.200.1` gives `https://192.168.200.1/routes/`. A gateway of `10.42.9.254` gives `https://10.42.9.254/routes/`. The installer never renumbers your LAN. [Find the address on your computer](docs/INSTALL.md#find-your-router-address).

## How it works

1. Supa Cudy manages Wi-Fi, Ethernet, PPPoE and upstream connections.
2. Nikki connects the Mihomo proxy engine to OpenWrt's packet routing.
3. Cudy Routes adds a local web panel, per-device selections, a subscription updater and two background services. One monitors connection quality. The other rechecks selections after an uplink change.

Profiles keep separate rules and server choices. Device names and reserved addresses stay with the same router. You can save another provider before switching. New devices start with shared rules. Personal rules take precedence. Automatic server selection is opt-in for each device.

Bring a **personal HTTPS subscription link** for a supported Clash/Mihomo server list or a compatible URI list. You can also use an image of a QR code that contains the link. The panel decodes it in the browser. It imports supported servers and keeps local policy separate from a provider's DNS and routing configuration. [Check compatibility and limits](docs/USAGE.md#subscription-compatibility).

## Set up with an AI assistant

Give a local assistant with browser, file and terminal access this message.

> Set up my Cudy TR3000-256 using https://github.com/ramdosx/cudy-routes. Read AI-SETUP.md first. Follow the steps for my current firmware, prepare recovery files and verify backups. Ask before each firmware write. Let me enter all passwords and my subscription locally. Report what you actually verified.

A chat-only assistant can guide you. An agent with local tools can build the bundle, check hardware, back up partitions, operate the firmware pages and install the panel. You handle power, cabling, device-specific approval and private inputs.

## Project status

Experimental. The reference device ran the firmware sequence and a private configuration of the routing panel. The public edition generates a fresh profile from your own subscription with 20 starter service groups. It contains no preconfigured provider, subscriber credentials, home network exports or vendor firmware.

The build, generated profile, isolated profile switches, rollback and first-run browser flow have been exercised separately. A complete clean-room install of this public edition on a second factory router is still pending. Keep an independent connection and a recovery plan. Uploading the wrong firmware can leave a router unable to boot.

## Development

Use Go 1.23 or newer, Python 3.9 or newer, curl and OpenSSH on macOS or Linux. The release checks also use Node.js. Use a clean checkout. The build downloads pinned dependencies and cross-compiles the router binaries.

```sh
python3 scripts/build.py --packages
(cd panel && go test ./... && go vet ./...)
(cd uplink && go test ./... && go vet ./...)
```

To validate the generated first profile against a local Mihomo executable, set `MIHOMO_BIN` to its absolute path and run `go test -count=1 ./...` inside `panel`. [Architecture and limitations](docs/ARCHITECTURE.md) explain the trust boundary, refresh logic and release checks.

## License

The original project code is licensed under [GNU GPL version 3](LICENSE) (GPL-3.0-only). Firmware, router packages and third-party libraries retain their own licenses. See [third-party components](THIRD-PARTY.md). This is an independent community project.
