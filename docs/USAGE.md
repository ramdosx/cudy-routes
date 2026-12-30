# Using Cudy Routes

Replace `<router-ip>` with the [gateway assigned by your Cudy](INSTALL.md#find-your-router-address). Open `https://<router-ip>/routes/` while connected to this router. The UI is in Russian. The English guide below follows each control by its position and function.

| Task | Where to go |
| --- | --- |
| Manage uplinks, wireless credentials and the ISP | `https://<router-ip>/supacudy/` |
| Pick countries, edit rules or add providers | `https://<router-ip>/routes/` |
| Diagnose services or inspect Nikki | `https://<router-ip>/cgi-bin/luci/` |

## Devices and routing

The first top tab lists devices. Select the row with the right IP. The pencil button edits the name. Confirming the name saves it immediately and leaves other pending edits untouched. The label survives disconnection and follows the MAC address. A randomized Wi-Fi address can create a new identity. A nickname by itself does not reserve an address.

The three mode buttons run from left to right.

1. **Rules** applies personal domains, personal groups, shared domains and shared groups in that order. The device's selected VPN handles the remaining traffic.
2. **Global** sends internet traffic through the selected VPN server without domain exceptions.
3. **Direct** bypasses the VPN for that device, including its DNS. Confirm only when this is intentional.

Choose an individual server or a country, then save the device settings. The initial save of a device policy reserves its current IP. New clients use shared rules by default. A fallback group and an explicit endpoint behave differently when a provider removes a server.

The second top tab contains shared rules. Personal rules appear in each device's policy tab and take priority. The starter list contains 20 editable service groups composed of example domain suffixes. Services can add domains over time. All starter routes follow the device. You can add your own domains or select another destination for a group. A manually selected direct route exposes the matching traffic to the local ISP.

## Subscription compatibility

Ask the provider for a **personal HTTPS subscription URL for Clash/Mihomo**. Many providers return different data to a web browser and to a proxy client. The router identifies itself as Mihomo. [Remnawave documents client-based responses](https://docs.rw/learn-en/templates/). See the [Mihomo provider formats](https://wiki.metacubex.one/config/proxy-providers/content/).

- Accepted inputs include a Clash YAML or JSON object with an inline `proxies` list, one URI per line, or Base64 of that URI list. Supported subsets include VLESS over TLS or REALITY, Trojan and Shadowsocks. Support varies by transport and cipher. Unsupported entries are skipped and counted.
- The input field accepts an HTTPS URL. A QR photo or screenshot must encode that URL. A single static URI, a proprietary app link, a WireGuard file, an OpenVPN file or an arbitrary Xray configuration needs a different importer. Ask for a compatible export. Some providers require a device slot, hardware ID or special headers. The generic importer supplies no app-specific identity.
- The subscription host must be publicly reachable over IPv4. Cross-host redirects, embedded user credentials and private destinations are rejected. Maximum response size is 1 MiB, with up to 512 input entries and 250 supported servers. Location labels are inferred from names and flags, without IP geolocation.
- The panel imports connection data only. It ignores provider-defined rules, remote lists, scripts and DNS settings. It does not reproduce a vendor's app-specific rule library. Use a provider you trust. The link and node credentials are stored in root-only files on the router. Treat every router backup as a credential.

## Profiles

Use the third top tab. The active profile is highlighted. Choose the main button below the list, enter a name and paste a link. The two buttons below the field support image upload and camera capture. Review the server count after the check.

**Start with defaults** creates independent settings. **Copy current settings** copies your rules and modes to the new profile. The panel attempts to keep server countries and asks you to map missing destinations. Review the devices listed as fully direct and the auto-selection policy. Select the primary VPN server. **Save in reserve** leaves the current network unchanged. **Activate** performs an isolated HTTPS check before switching. Switching affects the entire router and can interrupt connections.

Opening a stored profile restores its own settings and cached endpoints, while names and DHCP reservations stay shared. Keep a second valid subscription if continuity matters. Cached endpoints can work through a short provider outage. They cannot replace an expired account or a discontinued network. The panel never buys service or switches between providers automatically.

Only the active link refreshes, at minute 17 of each hour in router time. If a refresh fails, the previous configuration remains in place. If a pinned endpoint disappears, review the updated list through the active profile's update button. Leave the URL field empty to fetch the saved link, or enter a replacement from that provider.

## Quality and uplinks

Ping is only one signal. The monitor reads active connections and samples TLS setup, time to first byte and a bounded transfer. A larger probe requires evidence of slowdown. Enable automatic selection per device and choose permitted countries. A slow mobile uplink can affect every server. Compare direct and proxied performance before attributing a problem to one VPN node.

Select Ethernet or a wireless uplink in Supa Cudy. The uplink watcher checks for a stable route change, restarts the proxy core and checks selector recovery. No panel tab needs to remain open. If both direct and VPN traffic fail, first check the upstream gateway, PPPoE or hotspot.
