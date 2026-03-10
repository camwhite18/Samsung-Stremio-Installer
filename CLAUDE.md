# Stremio2Samsung

Go CLI tool for sideloading Stremio onto Samsung Tizen Smart TVs. Port of the [Samsung-Jellyfin-Installer](https://github.com/Jellyfin2Samsung/Samsung-Jellyfin-Installer) adapted for Stremio.

## Build & Run

```bash
go build -o stremio2samsung ./cmd/stremio2samsung
./stremio2samsung
```

## Architecture

```
cmd/stremio2samsung/main.go  - CLI entry point, interactive menu
internal/
  config/       - Constants (ports, URLs, error strings, cert params)
  platform/     - OS-specific logic (sdb patterns, data dirs, arp args)
  github/       - GitHub API client (fetch releases, download assets)
  discovery/    - Network scanning for Samsung TVs (port 26101, TV API)
  tvapi/        - Samsung TV REST API client (port 8001)
  sdb/          - TizenSdb binary management and command execution
  certificate/  - Samsung OAuth login + certificate generation (RSA, PKCS12)
  installer/    - Installation orchestration, WGT file handling
assets/ca/      - Bundled Samsung CA certificates for signing
```

## Key flows

- **TV Discovery**: Scans /24 subnets for port 26101 (Tizen dev), then probes port 8001 for TV info
- **Install**: Download .wgt -> connect sdb -> get DUID/capabilities -> handle certs -> resign -> install
- **Certificates**: Samsung OAuth on port 4794 -> generate RSA 2048 keypair -> submit CSRs to Samsung signing servers -> build .p12 files

## Data directory

User data stored at `~/.stremio2samsung/` (sdb binaries, downloads, certificates).

## Dependencies

- `software.sslmate.com/src/go-pkcs12` - PKCS#12 encoding for Samsung certificates
- External: `TizenSdb` binary (auto-downloaded from GitHub)
