---
page_title: "gwifi_group Data Source"
description: |-
  Reads summary metadata for the active Google Wifi / Nest Wifi mesh group.
---

# gwifi_group (Data Source)

Reads the active Google Wifi / Nest Wifi group including `group_id`, `hgs_structure_id`, primary `ssid`, `wan_ip`, `lan_ip`, `firmware_version`, `root_ap_id`, and `access_points`.

```hcl
data "gwifi_group" "home" {}

output "wan_ip" {
  value = data.gwifi_group.home.wan_ip
}
```
