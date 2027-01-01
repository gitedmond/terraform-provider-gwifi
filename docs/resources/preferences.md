---
page_title: "gwifi_preferences Resource"
description: |-
  Manages Google Home Graph structure-level Wi-Fi preferences (QoS, Notifications, Labs, ISP Access, AFC).
---

# gwifi_preferences (Resource)

Partial-safe singleton resource managing Google Home Graph structure preferences via `UsersService/GetUserPreferences` and `UsersService/SetUserPreferences` (`homegraph` OAuth scope).

```hcl
resource "gwifi_preferences" "home" {
  qos_video_conferencing = true
  qos_gaming             = true
  notify_new_device      = true
  isp_access             = false
}
```

## Import

```bash
tofu import gwifi_preferences.home <hgs_structure_id>
```
