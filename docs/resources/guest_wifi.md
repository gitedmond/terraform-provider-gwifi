---
page_title: "gwifi_guest_wifi Resource"
description: |-
  Manages Google Wifi / Nest Wifi Guest Wi-Fi.
---

# gwifi_guest_wifi (Resource)

Configures Guest Wi-Fi (`enabled`, `ssid`, sensitive `psk`, and optional `shared_station_ids`) via `NetworkSettingsService/UpdateGuestWirelessConfig`.

```hcl
resource "gwifi_guest_wifi" "guest" {
  enabled = true
  ssid    = "HomeGuest"
  psk     = var.guest_wifi_psk
}
```

## Import

```bash
tofu import gwifi_guest_wifi.guest <group_id>
```
