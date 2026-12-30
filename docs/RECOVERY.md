# Recovery and rollback

Prepare recovery **before** the first firmware change. Set `LAN_IF` to the [wired interface connected to the router](INSTALL.md#find-your-router-address). Keep a working wired adapter, verified stock image, configuration export, local instructions and separate internet access. Firmware recovery, configuration restoration and disabling routing are different operations.

## The router boots and SSH works

1. Confirm the wired gateway and host identity. Run `python3 scripts/router.py status --interface "$LAN_IF"` if the public kit was activated. A failure identifies a check to investigate. Check the service status, current clock, DNS and the upstream independently.
2. If an external Nikki edit triggered a profile conflict, save a private backup before reconciling it. Avoid overwriting a changed profile or deleting its hash. If the subscription is offline, select a valid saved profile in the panel.
3. During the first activation, ordinary failures trigger restoration of the previous Nikki configuration. Power loss and process termination can interrupt this. If the panel reports rollback failure, inspect the actual state before proceeding. Do not publish logs, configuration or partition images.
4. To deliberately restore ordinary **direct internet without VPN protection**, obtain the owner's permission. From a wired computer use an authenticated root SSH session on this router.

```sh
/usr/libexec/cudy-routes/disable --restore-direct-internet
```

This stops both monitors and Nikki, removes the kit's cron job and forwarding guards, restores the pre-activation Nikki configuration, and reloads the firewall. It leaves installed packages, credentials on disk and existing DHCP reservations. Recheck firewall state and DNS. For a full configuration rollback on this exact Supa build use LuCI's restore function with the verified `before-install.tar.gz` from the same unit. OpenWrt configuration backups do not uninstall packages. Review private files before selling or giving away the device.

## The management page disappeared after flashing

Keep power stable. Give the router time to finish. Check the cable on LAN 1G, the DHCP lease and which interface reaches the gateway. The gateway can change at every stage. Read the current wired DHCP lease. Example addresses in this guide are for orientation only. Temporarily isolate any other network using the same prefix. If a new SSH key appears, verify why it changed. Never suppress host verification globally.

## Stock recovery over isolated TFTP

Follow [Cudy's current procedure](https://www.cudy.com/blogs/faq/how-to-recovery-the-cudy-router-from-openwrt-firmware-to-cudy-official-firmware) and confirm the recovery file with the [model download center](https://www.cudy.com/pages/download-center/tr3000-256mb-1-0). This depends on a working stock bootloader. It can erase settings.

1. Verify that `images/recovery/recovery.bin` is the compatible **extracted stock** R103 image. The pinned reference is 2.5.46. Use only this directory as a read-only TFTP root.
2. Disconnect all other links. Connect the computer directly to LAN. Set wired IPv4 to `192.168.1.88/24` without a gateway. Bind a TFTP server only to that interface. Allow the required transfer on that isolated interface, leaving other firewall protections in place.
3. With owner approval and the device powered off, hold Reset and apply power. Release when the bootloader begins the transfer or the expected fast flashing starts. Wait through the transfer, flashing and reboot. Never interrupt flash power.
4. Stop TFTP, remove temporary firewall permissions, restore DHCP, and confirm the stock UI and both radios. Keep WAN disconnected until the device is secured.
5. If recovery fails, stop and contact Cudy. Never write generic bootloader, calibration or raw partition files. Factory and bdinfo belong to one device. A raw MTD backup is for expert recovery.

The reference installation did not need emergency TFTP recovery. A successful file download or TFTP simulation cannot prove recovery on your board.
