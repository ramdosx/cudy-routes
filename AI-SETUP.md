# AI-assisted installation

Copy the following prompt into an agent that can use your local browser and terminal. Keep this file and the installation guide available offline.

```text
Please install Cudy Routes from https://github.com/ramdosx/cudy-routes on my own router.
Work in my preferred language. Read README.md, docs/INSTALL.md, docs/RECOVERY.md
and docs/USAGE.md from one pinned commit. Follow the runbook below. Inspect local
files before running code. Perform all supported steps yourself. Give me one
physical action at a time. Keep my existing internet available separately.
Never ask me to paste passwords, subscription URLs, QR codes or backup files
into chat. Let me enter those in the verified local interface.
```

## Agent runbook

Use the computer's Ethernet port or a USB Ethernet adapter connected directly to the Cudy LAN port. No other router is required. Set `LAN_IF` to the actual wired interface, for example `export LAN_IF=en5` on a Mac or `export LAN_IF=eth0` on Linux. After each reboot, renew the wired lease and verify its gateway. Use `--host <current-ip>` instead of `--interface "$LAN_IF"` if the verified router address is known separately. Never assume that the host's internet default route points to the Cudy. Replace every `<router-ip>` placeholder before opening a URL.

1. Check your tools. Identify the exact board, printed flash size, hardware revision, firmware version, wired adapter and current LAN gateway. Keep the full serial private. Determine whether the device runs stock, intermediate OpenWrt, Supa Cudy or an existing Routes installation. Skip completed stages only with evidence. Never flash another router to create access.
2. Establish separate internet access for the host. Use a direct LAN cable to the Cudy. Check the route to each management IP before using it. Never join two DHCP servers. Stop if the target is ambiguous or power is unreliable.
3. Fetch a clean checkout over HTTPS, record `git rev-parse HEAD` and review the scripts. Prepare the bundle with `python3 scripts/build.py --packages`. For a stock unit, also run `python3 scripts/firmware.py` and review the flash warning in the installation guide. Confirm the exact intermediate image with the manufacturer's information for this unit. If the batch or flash is uncertain, stop before flashing. Never force an image or replace the bootloader.
4. For stock firmware, guide the owner through exporting settings. Prepare the isolated recovery directory and TFTP plan. Obtain explicit approval for the intermediate flash. Use the official browser upgrade page, verify the image and let the device finish. Reacquire DHCP. Verify the new gateway and SSH key on the isolated link.
5. On intermediate OpenWrt, run `python3 scripts/router.py backup --interface "$LAN_IF"`. Confirm all six partitions, sizes and hashes. Make and verify an independent private copy. Run `python3 scripts/router.py validate-supa --interface "$LAN_IF"`. Obtain separate confirmation for installing Supa Cudy and erasing intermediate settings. Use LuCI with Keep settings cleared. Wait for first boot. Never interpret a browser timeout as permission to flash again.
6. Secure the admin account and wireless network before reconnecting WAN. The owner sets private credentials. Confirm region, DHCP lease, exact board, release, kernel and current LAN. Have the owner configure an uplink in Supa Cudy. Test ordinary HTTPS before adding routing.
7. Run `python3 scripts/router.py check --interface "$LAN_IF"`. Show the package plan and explain the forwarding guard and possible service interruption. After consent run `python3 scripts/router.py install --interface "$LAN_IF"`. The SSH helper uses the address for the chosen stage. It never writes firmware. If Nikki is already installed, follow the panel-only instructions. Stop on a conflict.
8. Open `https://<router-ip>/routes/` with the current verified IPv4 address over the verified LAN. Hand control to the owner for login, personal link or QR, principal server choice and activation. Do not capture the screen or read form values during this step. The owner should see a server count before activating. Resolve unsupported formats with their provider.
9. Run `python3 scripts/router.py status --interface "$LAN_IF"`. Perform the acceptance checklist with a real LAN client. Ask separately before changing the live uplink or disconnecting an active network. Confirm that the initial profile still works when returning. Record any steps you could not verify.
10. Close temporary SSH connections, stop recovery services, restore the host network and leave the owner an installation summary. Include only versions, result, backup location, panel address and remaining risks. Never upload device data to GitHub or paste a router log into a public issue.

**Stop conditions** include missing approval, uncertain hardware identity, a digest mismatch, missing backups, an unexpected partition, a package conflict, failed image validation or a loss of local management. Report the last verified stage and the recovery step that corresponds to it. Do not retry a firmware write blindly.
