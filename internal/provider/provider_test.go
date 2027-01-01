// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider_test

import (
	"fmt"
	"testing"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer/mockfoyer"
	"github.com/gitedmond/terraform-provider-gwifi/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func testAccProtoV6ProviderFactories() map[string]func() (tfprotov6.ProviderServer, error) {
	return map[string]func() (tfprotov6.ProviderServer, error){
		"gwifi": providerserver.NewProtocol6WithError(provider.New("test")()),
	}
}

func providerBlock(srv *mockfoyer.Server) string {
	return fmt.Sprintf(`
provider "gwifi" {
  email         = "test@example.com"
  master_token  = "aas_et/test-master-token"
  android_id    = "0123456789abcdef"
  api_base_url  = %q
  grpc_target   = %q
  auth_url      = %q
  insecure_grpc = true
}
`, srv.HTTPServer.URL+"/v2", srv.GRPCAddr, srv.HTTPServer.URL+"/auth")
}

func TestProviderDataSourcesAndAllResourcesLifecycle(t *testing.T) {
	srv, err := mockfoyer.New()
	if err != nil {
		t.Fatalf("mockfoyer.New: %v", err)
	}
	defer srv.Close()

	base := providerBlock(srv)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Step 1: Data sources + Create all 9 resources
			{
				Config: base + `
data "gwifi_group" "home" {}

data "gwifi_stations" "proxmox" {
  name_filter    = "proxmox"
  connected_only = true
}

resource "gwifi_dns" "main" {
  mode         = "custom"
  ipv4_servers = ["192.168.86.10", "1.1.1.1"]
}

resource "gwifi_static_ip" "proxmox" {
  station_id = data.gwifi_stations.proxmox.stations[0].station_id
  ip_address = "192.168.86.20"
}

resource "gwifi_port_forward" "wireguard" {
  station_id     = gwifi_static_ip.proxmox.station_id
  wan_start_port = 51820
  lan_start_port = 51820
  protocol       = "udp"
}

resource "gwifi_port_forward" "ipv6_web" {
  station_id     = gwifi_static_ip.proxmox.station_id
  wan_start_port = 443
  protocol       = "tcp"
  ipv6           = true
}

resource "gwifi_network_features" "home" {
  ipv6             = true
  upnp             = false
  wpa3             = true
  bandwidth_160mhz = true
}

resource "gwifi_lan" "home" {
  ip_address      = "192.168.86.1"
  netmask         = "255.255.255.0"
  dhcp_pool_begin = "192.168.86.50"
  dhcp_pool_end   = "192.168.86.200"
}

resource "gwifi_guest_wifi" "guest" {
  enabled = true
  ssid    = "HomelabGuest"
  psk     = "supersecret123"
}

resource "gwifi_privacy" "home" {
  cloud_services  = true
  anonymous_stats = false
  nlos_stats      = false
}

resource "gwifi_station_name" "proxmox" {
  station_id    = data.gwifi_stations.proxmox.stations[0].station_id
  friendly_name = "proxmox-node-1"
}

resource "gwifi_preferences" "home" {
  qos_video_conferencing = true
  qos_gaming             = true
  notify_new_device      = true
  isp_access             = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gwifi_group.home", "group_id", "grp-test-001"),
					resource.TestCheckResourceAttr("data.gwifi_group.home", "hgs_structure_id", "struct-test-001"),
					resource.TestCheckResourceAttr("data.gwifi_group.home", "ssid", "TestHomeWifi"),
					resource.TestCheckResourceAttr("data.gwifi_stations.proxmox", "stations.#", "1"),
					resource.TestCheckResourceAttr("data.gwifi_stations.proxmox", "stations.0.station_id", "st-proxmox-01"),
					resource.TestCheckResourceAttr("gwifi_dns.main", "mode", "custom"),
					resource.TestCheckResourceAttr("gwifi_dns.main", "ipv4_servers.0", "192.168.86.10"),
					resource.TestCheckResourceAttr("gwifi_static_ip.proxmox", "ip_address", "192.168.86.20"),
					resource.TestCheckResourceAttr("gwifi_port_forward.wireguard", "wan_start_port", "51820"),
					resource.TestCheckResourceAttr("gwifi_port_forward.wireguard", "ip_address", "192.168.86.20"),
					resource.TestCheckResourceAttr("gwifi_port_forward.ipv6_web", "ipv6", "true"),
					resource.TestCheckResourceAttr("gwifi_network_features.home", "ipv6", "true"),
					resource.TestCheckResourceAttr("gwifi_network_features.home", "upnp", "false"),
					resource.TestCheckResourceAttr("gwifi_network_features.home", "wpa3", "true"),
					resource.TestCheckResourceAttr("gwifi_network_features.home", "bandwidth_160mhz", "true"),
					resource.TestCheckResourceAttr("gwifi_lan.home", "dhcp_pool_begin", "192.168.86.50"),
					resource.TestCheckResourceAttr("gwifi_guest_wifi.guest", "enabled", "true"),
					resource.TestCheckResourceAttr("gwifi_guest_wifi.guest", "ssid", "HomelabGuest"),
					resource.TestCheckResourceAttr("gwifi_privacy.home", "cloud_services", "true"),
					resource.TestCheckResourceAttr("gwifi_station_name.proxmox", "friendly_name", "proxmox-node-1"),
					resource.TestCheckResourceAttr("gwifi_preferences.home", "qos_video_conferencing", "true"),
					resource.TestCheckResourceAttr("gwifi_preferences.home", "notify_new_device", "true"),
				),
			},
			// Step 2: Update resources in-place & replace port forward
			{
				Config: base + `
resource "gwifi_dns" "main" {
  mode = "auto"
}

resource "gwifi_static_ip" "proxmox" {
  station_id = "st-proxmox-01"
  ip_address = "192.168.86.25"
}

resource "gwifi_port_forward" "wireguard" {
  station_id     = gwifi_static_ip.proxmox.station_id
  wan_start_port = 51821
  lan_start_port = 51820
  protocol       = "udp"
}

resource "gwifi_network_features" "home" {
  ipv6             = true
  upnp             = false
  wpa3             = false
  bandwidth_160mhz = true
}

resource "gwifi_lan" "home" {
  ip_address      = "192.168.86.1"
  netmask         = "255.255.255.0"
  dhcp_pool_begin = "192.168.86.60"
  dhcp_pool_end   = "192.168.86.210"
}

resource "gwifi_guest_wifi" "guest" {
  enabled = false
  ssid    = "HomelabGuest"
}

resource "gwifi_privacy" "home" {
  cloud_services  = true
  anonymous_stats = true
  nlos_stats      = false
}

resource "gwifi_station_name" "proxmox" {
  station_id    = "st-proxmox-01"
  friendly_name = "proxmox-pve"
}

resource "gwifi_preferences" "home" {
  qos_video_conferencing = false
  qos_gaming             = true
  notify_new_device      = false
  isp_access             = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gwifi_dns.main", "mode", "auto"),
					resource.TestCheckResourceAttr("gwifi_static_ip.proxmox", "ip_address", "192.168.86.25"),
					resource.TestCheckResourceAttr("gwifi_port_forward.wireguard", "wan_start_port", "51821"),
					resource.TestCheckResourceAttr("gwifi_network_features.home", "wpa3", "false"),
					resource.TestCheckResourceAttr("gwifi_lan.home", "dhcp_pool_begin", "192.168.86.60"),
					resource.TestCheckResourceAttr("gwifi_guest_wifi.guest", "enabled", "false"),
					resource.TestCheckResourceAttr("gwifi_privacy.home", "anonymous_stats", "true"),
					resource.TestCheckResourceAttr("gwifi_station_name.proxmox", "friendly_name", "proxmox-pve"),
					resource.TestCheckResourceAttr("gwifi_preferences.home", "qos_video_conferencing", "false"),
					resource.TestCheckResourceAttr("gwifi_preferences.home", "notify_new_device", "false"),
				),
			},
			// Step 3: ImportState check on gwifi_static_ip
			{
				ResourceName:      "gwifi_static_ip.proxmox",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}
