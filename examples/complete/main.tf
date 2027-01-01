terraform {
  required_providers {
    gwifi = {
      source  = "gitedmond/gwifi"
      version = "~> 0.1"
    }
  }
}

# Automatically reads ~/.config/gwifi/config.json (or GWIFI_* env vars)
provider "gwifi" {}

data "gwifi_group" "home" {}

data "gwifi_stations" "all" {
  connected_only = true
}

resource "gwifi_dns" "pihole" {
  mode         = "custom"
  ipv4_servers = ["192.168.86.10", "1.1.1.1"]
}

resource "gwifi_static_ip" "proxmox" {
  station_id = [for s in data.gwifi_stations.all.stations : s.station_id if s.friendly_name == "proxmox"][0]
  ip_address = "192.168.86.20"
}

resource "gwifi_port_forward" "wireguard" {
  station_id     = gwifi_static_ip.proxmox.station_id
  wan_start_port = 51820
  lan_start_port = 51820
  protocol       = "udp"
}

resource "gwifi_network_features" "home" {
  ipv6             = true
  wpa3             = true
  upnp             = false
  bandwidth_160mhz = true
}

resource "gwifi_lan" "home" {
  ip_address      = "192.168.86.1"
  netmask         = "255.255.255.0"
  dhcp_pool_begin = "192.168.86.20"
  dhcp_pool_end   = "192.168.86.250"
}

resource "gwifi_guest_wifi" "guest" {
  enabled = false
  ssid    = "HomeGuest"
}

resource "gwifi_privacy" "home" {
  cloud_services  = true
  anonymous_stats = false
  nlos_stats      = false
}

resource "gwifi_station_name" "proxmox" {
  station_id    = gwifi_static_ip.proxmox.station_id
  friendly_name = "proxmox-pve"
}

resource "gwifi_preferences" "home" {
  qos_video_conferencing = true
  qos_gaming             = true
  notify_new_device      = true
  isp_access             = false
}

output "network_summary" {
  value = {
    group_id = data.gwifi_group.home.group_id
    ssid     = data.gwifi_group.home.ssid
    wan_ip   = data.gwifi_group.home.wan_ip
    ap_count = length(data.gwifi_group.home.access_points)
  }
}
