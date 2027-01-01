---
page_title: "gwifi_dns Resource"
description: |-
  Manages Google Wifi / Nest Wifi DNS configuration.
---

# gwifi_dns (Resource)

Manages Google Wifi / Nest Wifi DNS mode (`auto`, `isp`, or `custom`) and custom IPv4/IPv6 DNS servers via `NetworkSettingsService/UpdateDns`.

```hcl
resource "gwifi_dns" "pihole" {
  mode         = "custom"
  ipv4_servers = ["192.168.86.10", "1.1.1.1"]
}
```

## Import

```bash
tofu import gwifi_dns.pihole <group_id>
```
