# Third-party components

The project source is GPL-3.0-only. Independent dependencies have their own notices and licensing terms.

- [Supa Cudy](https://github.com/supacode-org/supa-cudy) and [OpenWrt](https://openwrt.org/) provide the firmware environment. Factory and intermediate firmware are supplied by [Cudy](https://www.cudy.com/pages/download-center/tr3000-256mb-1-0).
- [Nikki](https://github.com/nikkinikki-org/OpenWrt-nikki/releases/tag/v1.27.0) and [Mihomo](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.35) are separate programs installed as router packages. The package lock lists the precise OpenWrt components and their digests.
- [jsQR 1.4.0](https://github.com/cozmo/jsQR) is distributed under Apache-2.0. The build verifies the npm archive and places its license beside the browser script. Decoding runs locally.
- [go-yaml v3.0.1](https://github.com/go-yaml/yaml/tree/v3.0.1) is used for reading subscription data. Its license and notice are included in locally generated bundles, along with the Go toolchain's license.

Firmware, external packages and compiled artifacts are downloaded or generated locally. Before redistributing a binary package, review the applicable notice, source and distribution obligations for all components.
