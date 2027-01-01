---
page_title: "gwifi_network_features Resource"
description: |-
  Manages Google Wifi / Nest Wifi network feature flags.
---

# gwifi_network_features (Resource)

Partial-safe singleton resource managing `ipv6`, `upnp`, `wpa3`, `bandwidth_160mhz`, `bridge_mode`, `mesh_enabled`, and `local_speedtest`. Any omitted attribute is left untouched on the router.

```hcl
resource "gwifi_network_features" "home" {
  ipv6 = true
  wpa3 = true
  upnp = false
}
```

## Import

```bash
tofu import gwifi_network_features.home <group_id>
```
