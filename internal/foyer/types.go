// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer

import "strings"

const (
	DefaultFoyerHost     = "googlehomefoyer-pa.googleapis.com"
	DefaultAPIBaseURL    = "https://googlehomefoyer-pa.googleapis.com/v2"
	DefaultGRPCTarget    = "googlehomefoyer-pa.googleapis.com:443"
	DefaultAuthURL       = "https://android.clients.google.com/auth"
	DefaultOAuthScope    = "oauth2:https://www.googleapis.com/auth/accesspoints"
	FallbackOAuthScope   = "oauth2:https://www.google.com/accounts/OAuthLogin"
	HomeGraphOAuthScope  = "oauth2:https://www.googleapis.com/auth/homegraph"
	GoogleHomeAppPackage = "com.google.android.apps.chromecast.app"
	GoogleHomeClientSig  = "24bb24c05e47e0aefa68a58a766179d9b613a600"

	MethodUpdateDNS             = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateDns"
	MethodCreatePortForwarding  = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/CreatePortForwarding"
	MethodCreateExposedPort     = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/CreateExposedPort"
	MethodDeleteExposedPort     = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/DeleteExposedPort"
	MethodUpdateStationStaticIP = "/google.wirelessaccess.accesspoints.v2.StationsService/UpdateStationStaticIp"
	MethodUpdateIPv6            = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateIpv6Config"
	MethodUpdateUPnP            = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateUpnpConfig"
	MethodUpdateLANAddresses    = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateLanAddresses"
	MethodUpdateWPA3            = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateWpa3"
	MethodUpdateSpectrumConfig  = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateSpectrumConfig"
	MethodUpdateGuestWiFi       = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateGuestWirelessConfig"
	MethodUpdateBridgeMode      = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateBridgeMode"
	MethodUpdateMeshNetwork     = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/UpdateMeshNetwork"
	MethodEnableLocalSpeedTest  = "/google.wirelessaccess.accesspoints.v2.NetworkSettingsService/EnableLocalSpeedTest"
	MethodUpdateStationName     = "/google.wirelessaccess.accesspoints.v2.StationsService/UpdateStationName"
	MethodUpdateDataCollection  = "/google.wirelessaccess.accesspoints.v2.UtilityService/UpdateDataCollection"
	MethodGetUserPreferences    = "/google.internal.home.foyer.v1.UsersService/GetUserPreferences"
	MethodSetUserPreferences    = "/google.internal.home.foyer.v1.UsersService/SetUserPreferences"
)

// Verified Home Graph preference selectors (bcla enum).
var PrefSelectors = map[string]int{
	"qos":           82,
	"labs":          84,
	"channel":       85,
	"notifications": 99,
	"isp-access":    115,
	"afc":           142,
}

// PrefCategorySpec binds a friendly preference attribute to its Home Graph selector and category ID (bckz).
type PrefCategorySpec struct {
	Selector   string
	SelectorID int
	CategoryID int
}

// Verified Home Graph preference categories (bckz enum).
var PrefCategories = map[string]PrefCategorySpec{
	"qos_video_conferencing":      {Selector: "qos", SelectorID: 82, CategoryID: 919},
	"qos_gaming":                  {Selector: "qos", SelectorID: 82, CategoryID: 920},
	"qos_voip":                    {Selector: "qos", SelectorID: 82, CategoryID: 921},
	"labs_safe_filtering_primary": {Selector: "labs", SelectorID: 84, CategoryID: 1011},
	"labs_safe_filtering_guest":   {Selector: "labs", SelectorID: 84, CategoryID: 1012},
	"notify_new_device":           {Selector: "notifications", SelectorID: 99, CategoryID: 701},
	"notify_new_device_guest":     {Selector: "notifications", SelectorID: 99, CategoryID: 702},
	"notify_psk_mismatch":         {Selector: "notifications", SelectorID: 99, CategoryID: 737},
	"notify_offline":              {Selector: "notifications", SelectorID: 99, CategoryID: 941},
	"isp_access":                  {Selector: "isp-access", SelectorID: 115, CategoryID: 1264},
	"afc":                         {Selector: "afc", SelectorID: 142, CategoryID: 1588},
}

// GroupsResponse models GET /v2/groups.
type GroupsResponse struct {
	Groups []Group `json:"groups"`
}

// Group models a Google Wifi / Nest Wifi mesh network group.
type Group struct {
	ID              string         `json:"id"`
	HgsStructureID  string         `json:"hgsStructureId"`
	AccessPoints    []AccessPoint  `json:"accessPoints"`
	GroupProperties *GroupProps    `json:"groupProperties,omitempty"`
	GroupSettings   *GroupSettings `json:"groupSettings,omitempty"`
}

type GroupProps struct {
	OtherProperties *struct {
		FirmwareVersion string `json:"firmwareVersion"`
	} `json:"otherProperties,omitempty"`
	WanProperties *struct {
		IPAddress string `json:"ipAddress"`
	} `json:"wanProperties,omitempty"`
}

type AccessPoint struct {
	ID                    string      `json:"id"`
	AccessPointProperties *APProps    `json:"accessPointProperties,omitempty"`
	AccessPointSettings   *APSettings `json:"accessPointSettings,omitempty"`
}

type APProps struct {
	IsGroupRoot     bool   `json:"isGroupRoot"`
	IsBridged       bool   `json:"isBridged"`
	HardwareType    string `json:"hardwareType"`
	FirmwareVersion string `json:"firmwareVersion"`
	IPAddress       string `json:"ipAddress"`
	HybridDevice    bool   `json:"hybridDevice"`
	OperatingMode   string `json:"operatingMode"`
}

type APSettings struct {
	AccessPointOtherSettings *struct {
		RoomData *struct {
			Name string `json:"name"`
		} `json:"roomData,omitempty"`
	} `json:"accessPointOtherSettings,omitempty"`
}

type GroupSettings struct {
	WlanSettings          *WlanSettings          `json:"wlanSettings,omitempty"`
	GuestWirelessSettings *GuestWirelessSettings `json:"guestWirelessSettings,omitempty"`
	WanSettings           *WanSettings           `json:"wanSettings,omitempty"`
	LanSettings           *LanSettings           `json:"lanSettings,omitempty"`
	Wpa3Settings          *Wpa3Settings          `json:"wpa3Settings,omitempty"`
	SpectrumSettings      *SpectrumSettings      `json:"spectrumSettings,omitempty"`
	SpectrumConfig        *SpectrumSettings      `json:"spectrumConfig,omitempty"`
	OtherSettings         *OtherSettings         `json:"otherSettings,omitempty"`
	DnsSettings           *DNSConfig             `json:"dnsSettings,omitempty"`
	StaticIPAssignments   []StaticIPMapping      `json:"staticIpAssignments,omitempty"`
	PortForwardingMap     []PortForwardMapping   `json:"portForwardingMappings,omitempty"`
	ExposedPorts          []PortForwardMapping   `json:"exposedPorts,omitempty"`
}

type WlanSettings struct {
	PrimarySsid string `json:"primarySsid"`
	Ssid        string `json:"ssid"`
}

type GuestWirelessSettings struct {
	Enabled          bool     `json:"enabled"`
	GuestSsid        string   `json:"guestSsid"`
	Ssid             string   `json:"ssid"`
	SharedStationIDs []string `json:"sharedStationIds,omitempty"`
}

type WanSettings struct {
	DnsConfig   *DNSConfig `json:"dnsConfig,omitempty"`
	IPv6Enabled bool       `json:"ipv6Enabled"`
	UPnPEnabled bool       `json:"upnpEnabled"`
}

type DNSConfig struct {
	DnsMode     string   `json:"dnsMode"`
	Mode        string   `json:"mode"`
	Servers     []string `json:"servers,omitempty"`
	IPv4Servers []string `json:"ipv4Servers,omitempty"`
	IPv6Servers []string `json:"ipv6Servers,omitempty"`
}

type LanSettings struct {
	IPAddress              string               `json:"ipAddress"`
	Netmask                string               `json:"netmask"`
	DhcpPoolBegin          string               `json:"dhcpPoolBegin"`
	DhcpPoolEnd            string               `json:"dhcpPoolEnd"`
	StaticIPMappings       []StaticIPMapping    `json:"staticIpMappings,omitempty"`
	PortForwardingMappings []PortForwardMapping `json:"portForwardingMappings,omitempty"`
	ExposedPorts           []PortForwardMapping `json:"exposedPorts,omitempty"`
}

type StaticIPMapping struct {
	StationID string `json:"stationId"`
	IPAddress string `json:"ipAddress"`
}

type PortForwardMapping struct {
	StationID    string `json:"stationId"`
	IPAddress    string `json:"ipAddress"`
	WanStartPort int    `json:"wanStartPort"`
	WanEndPort   int    `json:"wanEndPort"`
	StartPort    int    `json:"startPort"`
	EndPort      int    `json:"endPort"`
	LanStartPort int    `json:"lanStartPort"`
	InternalPort int    `json:"internalPort"`
	Protocol     string `json:"protocol"`
	ForwardTCP   bool   `json:"forwardTcp"`
	ForwardUDP   bool   `json:"forwardUdp"`
	IPv6         bool   `json:"ipv6"`
}

type Wpa3Settings struct {
	Enabled bool `json:"enabled"`
}

type SpectrumSettings struct {
	Enable160Mhz           *bool `json:"enable160Mhz,omitempty"`
	Bandwidth160MhzEnabled *bool `json:"bandwidth160MhzEnabled,omitempty"`
}

type OtherSettings struct {
	DataCollectionSettings *DataCollectionSettings `json:"dataCollectionSettings,omitempty"`
	LocalSpeedTestEnabled  *bool                   `json:"localSpeedTestEnabled,omitempty"`
	MeshEnabled            *bool                   `json:"meshEnabled,omitempty"`
}

type DataCollectionSettings struct {
	BackgroundDataCollectionOptIn *bool `json:"backgroundDataCollectionOptIn,omitempty"`
	AnonymousStatsOptIn           *bool `json:"anonymousStatsOptIn,omitempty"`
	NlosStatsOptIn                *bool `json:"nlosStatsOptIn,omitempty"`
}

// StationsResponse models GET /v2/groups/{id}/stations.
type StationsResponse struct {
	Stations []Station `json:"stations"`
}

// Station models a LAN client device.
type Station struct {
	ID             string `json:"id"`
	FriendlyName   string `json:"friendlyName"`
	CuratedOuiName string `json:"curatedOuiName"`
	StationType    string `json:"stationType"`
	IPAddress      string `json:"ipAddress"`
	MacAddress     string `json:"macAddress"`
	Connected      bool   `json:"connected"`
	WirelessBand   string `json:"wirelessBand"`
	ConnectionType string `json:"connectionType"`
	AccessPointID  string `json:"apId"`
}

// OperationResponse models GET /v2/operations/{id}.
type OperationResponse struct {
	OperationID    string `json:"operationId"`
	OperationState string `json:"operationState"`
}

// PreferenceItem models a leaf entry from UsersService/GetUserPreferences.
type PreferenceItem struct {
	CategoryID  int
	BcliHex     string
	Title       string
	Description string
	ValueType   string
	Enabled     *bool
	IntValue    *int64
	StrValue    *string
}

// PreferenceUpdate models a single toggle update in UsersService/SetUserPreferences.
type PreferenceUpdate struct {
	CategoryID int
	BcliHex    string
	Enabled    bool
}

// NormalizeDNSMode normalizes Foyer DNS mode values to "auto", "isp", or "custom".
func NormalizeDNSMode(raw string) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(u, "CUSTOM"):
		return "custom"
	case strings.Contains(u, "ISP"):
		return "isp"
	default:
		return "auto"
	}
}

// DNSModeToCode maps "auto", "isp", "custom" to Proto3 enum integers (1, 2, 3).
func DNSModeToCode(mode string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "auto", "automatic":
		return 1, true
	case "isp":
		return 2, true
	case "custom":
		return 3, true
	default:
		return 0, false
	}
}

// NormalizeProtocol normalizes protocol strings or TCP/UDP flags to "tcp", "udp", or "both".
func NormalizeProtocol(raw string, fwdTCP, fwdUDP bool) string {
	u := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(u, "BOTH") || strings.Contains(u, "TCP_UDP") || u == "TCP+UDP":
		return "both"
	case strings.Contains(u, "UDP"):
		return "udp"
	case strings.Contains(u, "TCP"):
		return "tcp"
	case fwdTCP && fwdUDP:
		return "both"
	case fwdUDP:
		return "udp"
	default:
		return "tcp"
	}
}

// ProtocolFlags converts "tcp", "udp", or "both" into (forwardTCP, forwardUDP).
func ProtocolFlags(proto string) (bool, bool, bool) {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "tcp":
		return true, false, true
	case "udp":
		return false, true, true
	case "both", "tcp_udp":
		return true, true, true
	default:
		return false, false, false
	}
}

// NormalizedStaticIPs returns static IP mappings from either LanSettings or top-level GroupSettings.
func (g *Group) NormalizedStaticIPs() []StaticIPMapping {
	if g == nil || g.GroupSettings == nil {
		return nil
	}
	if g.GroupSettings.LanSettings != nil && len(g.GroupSettings.LanSettings.StaticIPMappings) > 0 {
		return g.GroupSettings.LanSettings.StaticIPMappings
	}
	return g.GroupSettings.StaticIPAssignments
}

// NormalizedPortForwards returns all IPv4 and IPv6 port rules normalized.
func (g *Group) NormalizedPortForwards() []PortForwardMapping {
	if g == nil || g.GroupSettings == nil {
		return nil
	}
	var raw []struct {
		m    PortForwardMapping
		ipv6 bool
	}
	gs := g.GroupSettings
	if gs.LanSettings != nil {
		for _, m := range gs.LanSettings.PortForwardingMappings {
			raw = append(raw, struct {
				m    PortForwardMapping
				ipv6 bool
			}{m, m.IPv6})
		}
		for _, m := range gs.LanSettings.ExposedPorts {
			raw = append(raw, struct {
				m    PortForwardMapping
				ipv6 bool
			}{m, true})
		}
	}
	for _, m := range gs.PortForwardingMap {
		raw = append(raw, struct {
			m    PortForwardMapping
			ipv6 bool
		}{m, m.IPv6})
	}
	for _, m := range gs.ExposedPorts {
		raw = append(raw, struct {
			m    PortForwardMapping
			ipv6 bool
		}{m, true})
	}

	out := make([]PortForwardMapping, 0, len(raw))
	for _, item := range raw {
		m := item.m
		m.IPv6 = item.ipv6
		if m.WanStartPort == 0 {
			m.WanStartPort = m.StartPort
		}
		if m.WanEndPort == 0 {
			if m.EndPort > 0 {
				m.WanEndPort = m.EndPort
			} else {
				m.WanEndPort = m.WanStartPort
			}
		}
		if m.LanStartPort == 0 {
			if m.InternalPort > 0 {
				m.LanStartPort = m.InternalPort
			} else if !m.IPv6 {
				m.LanStartPort = m.WanStartPort
			}
		}
		m.Protocol = NormalizeProtocol(m.Protocol, m.ForwardTCP, m.ForwardUDP)
		if m.WanStartPort > 0 {
			out = append(out, m)
		}
	}
	return out
}

// RootAPID returns the ID of the primary/root access point in the group.
func (g *Group) RootAPID() string {
	if g == nil {
		return ""
	}
	for _, ap := range g.AccessPoints {
		if ap.AccessPointProperties != nil && ap.AccessPointProperties.IsGroupRoot {
			return ap.ID
		}
	}
	if len(g.AccessPoints) > 0 {
		return g.AccessPoints[0].ID
	}
	return ""
}

// IsBridged returns true if the root AP reports Bridge Mode.
func (g *Group) IsBridged() bool {
	if g == nil {
		return false
	}
	for _, ap := range g.AccessPoints {
		if ap.AccessPointProperties != nil && ap.AccessPointProperties.IsGroupRoot {
			return ap.AccessPointProperties.IsBridged || strings.EqualFold(ap.AccessPointProperties.OperatingMode, "BRIDGE")
		}
	}
	return false
}
