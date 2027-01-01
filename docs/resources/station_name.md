---
page_title: "gwifi_station_name Resource"
description: |-
  Assigns a friendly label to a LAN client device.
---

# gwifi_station_name (Resource)

Declaratively names a LAN client device via `StationsService/UpdateStationName`.

```hcl
resource "gwifi_station_name" "proxmox" {
  station_id    = gwifi_static_ip.proxmox.station_id
  friendly_name = "proxmox-pve"
}
```

## Import

```bash
tofu import gwifi_station_name.proxmox <group_id>/<station_id>
```
