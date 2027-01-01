---
page_title: "gwifi_stations Data Source"
description: |-
  Lists known and connected LAN client devices (stations).
---

# gwifi_stations (Data Source)

Lists LAN client stations so you can bind `gwifi_static_ip`, `gwifi_port_forward`, and `gwifi_station_name` by device name or MAC address instead of hardcoding UUIDs.

```hcl
data "gwifi_stations" "servers" {
  name_filter    = "proxmox"
  connected_only = true
}
```
