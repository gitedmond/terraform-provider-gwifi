# terraform-provider-gwifi

[![CI](https://github.com/gitedmond/terraform-provider-gwifi/actions/workflows/ci.yml/badge.svg)](https://github.com/gitedmond/terraform-provider-gwifi/actions/workflows/ci.yml)
[![GitHub Release](https://img.shields.io/github/v/release/gitedmond/terraform-provider-gwifi)](https://github.com/gitedmond/terraform-provider-gwifi/releases/latest)
[![License: MITNC-1.0](https://img.shields.io/badge/license-MITNC--1.0-blue)](LICENSE)

**Pure-Go Terraform & OpenTofu provider (Protocol v6) for Google Wifi and Nest Wifi.**

> Sister project to [`gwifi`](https://github.com/gitedmond/google-wifi-api) and [`apkgrpc`](https://github.com/gitedmond/apkgrpc). Zero Python required at runtime — compiles to a single native binary speaking Google Home's Foyer REST v2 and HTTP/2 Proto3 gRPC APIs directly.

---

## Why `terraform-provider-gwifi`?

Google Wifi and Nest Wifi only expose write controls inside the Google Home mobile app. `terraform-provider-gwifi` brings your home router into the **exact same Terraform / OpenTofu GitOps repo** you already use for Proxmox, Cloudflare, Tailscale, Docker, and Kubernetes:

- **Zero Python runtime dependency:** Built on HashiCorp's official `terraform-plugin-framework` (Protocol v6) with a pure-Go Google Play Services OAuth token minter, pure-Go Proto3 wire codec, and native HTTP/2 gRPC transport.
- **Shared auth with `gwifi auth`:** Automatically reads `~/.config/gwifi/config.json` (zero double login) or accepts `GWIFI_EMAIL`, `GWIFI_MASTER_TOKEN`, `GWIFI_ANDROID_ID`, and `GWIFI_GROUP_ID` environment variables for CI/CD.
- **Full CRUD + `import` support across 9 resources & 2 data sources:** Including Home Graph structure preferences (`UsersService/{Get,Set}UserPreferences` for QoS, Notifications, Wi-Fi Labs, ISP Access, and AFC).
- **Concurrency-safe & partial-safe:** Serializes Foyer writes with a client mutex (safe with Terraform's parallel execution graph) and leaves omitted flags untouched on singleton feature/privacy/preference resources.

---

## Architecture

```mermaid
flowchart LR
    HCL["main.tf (HCL)\nTerraform / OpenTofu"] -->|Plugin Protocol v6| P["terraform-provider-gwifi\n(Go Plugin Framework)"]
    P --> AUTH["internal/foyer/auth.go\n~/.config/gwifi/config.json\nor GWIFI_* env vars"]
    AUTH --> GPS["android.clients.google.com/auth\n(Per-scope OAuth2 token cache)"]
    P --> CLIENT["internal/foyer/client.go\n+ internal/foyer/wire.go"]
    CLIENT -->|REST GET /v2/groups| REST["googlehomefoyer-pa.googleapis.com/v2"]
    CLIENT -->|HTTP/2 Proto3 gRPC| GRPC["googlehomefoyer-pa.googleapis.com:443\nNetworkSettingsService\nStationsService\nUtilityService\nUsersService"]
```

---

## Supported Resources & Data Sources

### Data Sources
- **`gwifi_group`** — Active mesh group ID, `hgs_structure_id`, SSID, WAN/LAN IP, firmware version, root AP ID, and access point list.
- **`gwifi_stations`** — Known & connected LAN devices (`station_id`, `friendly_name`, `mac_address`, `ip_address`, `connected`, `wireless_band`) with `name_filter`, `mac_filter`, and `connected_only`.

### Managed Resources
| Resource | Backing RPC | Supports `import` |
| --- | --- | --- |
| `gwifi_dns` | `NetworkSettingsService/UpdateDns` | Yes (`<group_id>`) |
| `gwifi_static_ip` | `StationsService/UpdateStationStaticIp` | Yes (`<group_id>/<station_id>`) |
| `gwifi_port_forward` | `CreatePortForwarding` / `CreateExposedPort` / `DeleteExposedPort` | Yes (`<group_id>/<v4\|v6>/<proto>/<ws>-<we>/<ls>/<station_id>`) |
| `gwifi_network_features` | `UpdateIpv6Config`, `UpdateUpnpConfig`, `UpdateWpa3`, `UpdateSpectrumConfig`, `UpdateBridgeMode`, `UpdateMeshNetwork`, `EnableLocalSpeedTest` | Yes (`<group_id>`) |
| `gwifi_lan` | `NetworkSettingsService/UpdateLanAddresses` | Yes (`<group_id>`) |
| `gwifi_guest_wifi` | `NetworkSettingsService/UpdateGuestWirelessConfig` | Yes (`<group_id>`) |
| `gwifi_privacy` | `UtilityService/UpdateDataCollection` | Yes (`<group_id>`) |
| `gwifi_station_name` | `StationsService/UpdateStationName` | Yes (`<group_id>/<station_id>`) |
| `gwifi_preferences` | `UsersService/{Get,Set}UserPreferences` (`homegraph` scope) | Yes (`<hgs_structure_id>`) |

---

## Quickstart

### 1. Authenticate (One-Time)
Run [`gwifi auth`](https://github.com/gitedmond/google-wifi-api) to populate `~/.config/gwifi/config.json`, or export `GWIFI_EMAIL`, `GWIFI_MASTER_TOKEN`, and `GWIFI_ANDROID_ID`.

### 2. Local Build & `dev_overrides`

```bash
git clone https://github.com/gitedmond/terraform-provider-gwifi.git
cd terraform-provider-gwifi
go build -o terraform-provider-gwifi .   # Windows: terraform-provider-gwifi.exe
```

Create a `~/.terraformrc` (or `%APPDATA%\terraform.rc` on Windows):

```hcl
provider_installation {
  dev_overrides {
    "gitedmond/gwifi" = "/path/to/terraform-provider-gwifi"
  }
  direct {}
}
```

### 3. Write HCL (`main.tf`)

```hcl
terraform {
  required_providers {
    gwifi = {
      source = "gitedmond/gwifi"
    }
  }
}

provider "gwifi" {}

data "gwifi_group" "home" {}
data "gwifi_stations" "all" {}

resource "gwifi_dns" "pihole" {
  mode         = "custom"
  ipv4_servers = ["192.168.86.10", "1.1.1.1"]
}

resource "gwifi_network_features" "home" {
  ipv6 = true
  wpa3 = true
  upnp = false
}

resource "gwifi_preferences" "qos" {
  qos_video_conferencing = true
  qos_gaming             = true
  notify_new_device      = true
}
```

Then run `tofu plan` / `terraform plan`! See [examples/complete/main.tf](examples/complete/main.tf) and [examples/import-existing/imports.tf](examples/import-existing/imports.tf).

---

## Testing

All tests run 100% offline against an in-process mock Google OAuth + Foyer REST + HTTP/2 Proto3 gRPC server (`internal/foyer/mockfoyer`):

```bash
go vet ./...
go test -race -v ./...
```

---

## Disclaimer

Unofficial, independent open-source project. Not affiliated with, endorsed by, or supported by Google LLC. Google Wifi, Nest Wifi, and Google Home are trademarks of Google LLC.

## License

`MIT + NO CLAUDE License (MITNC-1.0)` — see [LICENSE](LICENSE).
