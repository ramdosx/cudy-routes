# Architecture and test boundaries

## Runtime

The system targets a single bridged LAN with a private IPv4 gateway, a trusted management client and the pinned Nikki package set. It assumes the built-in login CGI, ubus client and reservation methods, uhttpd, firewall4 and the expected Nikki UCI keys. The CGI reads the actual address and mask from ubus. The Host header and HTTPS Origin must match the router. The initial LAN prefix is recorded on first activation. An address change after installation requires a deliberate migration of reservations and generated rules. The panel blocks stale configuration writes. Porting to other boards requires additional work.

| Component | Location | Responsibility |
| --- | --- | --- |
| Web UI | `/www/routes/` | Device list, profile preview, local QR decoding, shared and personal rules |
| Go CGI | `/www/cgi-bin/routes` | Check HTTPS origin and admin session, compile and validate profiles, manage selectors |
| Local state | `/etc/routes/` | Device preferences, private profiles, current template and previous Nikki settings |
| Mihomo profile | `/etc/nikki/profiles/Travel.yaml` | Generated policy referencing the local server file |
| Nikki runtime | `/etc/nikki/run/` | Active configuration and provider data |
| Route guards | `/etc/nftables.d/85-travel.nft`, `86-routes.nft` | Protect forwarding and reserved addresses |
| Updater | `/usr/libexec/cudy-routes/refresh` | Refresh the active subscription under a lock |
| Monitors | `route-quality` and `travel-uplink` | Per-device quality selection and uplink recovery |

Profiles use a stable generated device key derived from the MAC. Reservations bind the current address for route generation. A private profile snapshot is taken when leaving a provider. Returning merges current device names and addresses with that profile's saved rules. Newly encountered devices receive the profile defaults.

The public edition uses a local domain list in `panel/starter.go`. Update the titles in `panel/titles.json` when adding categories. A provider profile cannot replace DNS, firewall policy, local actions or service definitions. All groups follow the device initially. The IPv4 forwarding guard blocks ordinary forwarded traffic outside the proxy path except for explicitly configured direct clients. Direct rules handled by the core can still use the ISP. IPv6 proxying is disabled. Test DNS, IPv6 and direct exceptions on the actual network.

## Privacy and failure handling

The router downloads subscription contents directly over HTTPS. The browser sees preview metadata and the link the owner enters. The candidate stays in a private temporary file with a ten-minute validity period. Credentials in persistent profiles are protected by filesystem permissions, without encryption at rest. Use a verified TLS connection, a strong administrator password and local access only. Remove credentials before transferring hardware. Do not publish backups.

Before switching, the router validates a generated configuration and probes the main endpoint in a separate local Mihomo instance against `https://www.gstatic.com/generate_204`. It verifies rules and selected servers after reload and attempts to restore prior files and selectors on error. A power cut can interrupt the multi-file transaction. A successful main probe says nothing about the other nodes. Quality sampling uses bounded requests to Google static content, including direct control traffic. The starter template requests DNS over HTTPS from Cloudflare and Google. These services must be reachable for the corresponding features.

A valid subscription is still required when switching providers. The monitor chooses among permitted nodes of the active profile. It never changes provider accounts. Quality sampling on recognized metered links has a 16 MiB daily payload budget including up to 4 MiB for deeper checks. Transport overhead, manual actions, subscription downloads and application traffic are additional. The usage ledger is temporary and resets on reboot.

## Releasing changes

Run `python3 scripts/check.py` and build both bundles. Check a clean checkout and the exact firmware hashes. Before claiming hardware support, complete the acceptance checklist on a separate unit. Include first boot, USB power interruption recovery planning, rollback, selectors, a real subscription refresh, DNS behavior, mobile uplinks and restart persistence. Never run destructive recovery tests on the only working router.

This repository contains source code and download metadata. Exclude bundle archives, caches, credentials, personal rules, screenshots of real clients, device exports and logs from commits. Report defects using synthetic example domains and sanitized errors.
