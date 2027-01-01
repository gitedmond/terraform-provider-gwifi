---
page_title: "gwifi_static_ip Resource"
description: |-
  Manages a DHCP static IPv4 reservation for a station.
---

# gwifi_static_ip (Resource)

Creates, updates, and deletes a DHCP static IPv4 reservation via `StationsService/UpdateStationStaticIp`.

```hcl
resource "gwifi_static_ip" "proxmox" {
  station_id = data.gwifi_stations.all.stations[0].station_id
  ip_address = "192.168.86.20"
}
```

## Import

```bash
tofu import gwifi_static_ip.proxmox <group_id>/<station_id>
```
