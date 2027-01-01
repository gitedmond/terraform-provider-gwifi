---
page_title: "gwifi_port_forward Resource"
description: |-
  Manages an IPv4 port forwarding or IPv6 exposed port rule.
---

# gwifi_port_forward (Resource)

Creates an IPv4 NAT port forwarding rule (`CreatePortForwarding`) or IPv6 exposed port opening (`CreateExposedPort`) and removes it cleanly via `DeleteExposedPort`.

```hcl
resource "gwifi_port_forward" "wireguard" {
  station_id     = gwifi_static_ip.proxmox.station_id
  wan_start_port = 51820
  lan_start_port = 51820
  protocol       = "udp"
}
```

## Import

```bash
tofu import gwifi_port_forward.wireguard <group_id>/v4/udp/51820-51820/51820/<station_id>
```
