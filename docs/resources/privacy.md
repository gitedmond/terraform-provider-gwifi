---
page_title: "gwifi_privacy Resource"
description: |-
  Manages Google Wifi cloud services and telemetry opt-in flags.
---

# gwifi_privacy (Resource)

Partial-safe singleton resource managing `cloud_services`, `anonymous_stats`, and `nlos_stats` via `UtilityService/UpdateDataCollection`.

```hcl
resource "gwifi_privacy" "home" {
  cloud_services  = true
  anonymous_stats = false
  nlos_stats      = false
}
```

## Import

```bash
tofu import gwifi_privacy.home <group_id>
```
