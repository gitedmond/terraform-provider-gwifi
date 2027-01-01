---
page_title: "gwifi_lan Resource"
description: |-
  Manages router LAN IPv4 address, netmask, and DHCP lease pool.
---

# gwifi_lan (Resource)

Configures the router LAN subnet and DHCP pool via `NetworkSettingsService/UpdateLanAddresses`. Validates contiguous CIDR netmasks and ensures `dhcp_pool_begin`..`dhcp_pool_end` lie inside the subnet.

```hcl
resource "gwifi_lan" "home" {
  ip_address      = "192.168.86.1"
  netmask         = "255.255.255.0"
  dhcp_pool_begin = "192.168.86.20"
  dhcp_pool_end   = "192.168.86.250"
}
```

## Import

```bash
tofu import gwifi_lan.home <group_id>
```
