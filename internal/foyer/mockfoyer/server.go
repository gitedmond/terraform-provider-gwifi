// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

// Package mockfoyer provides an in-process stateful mock Google Play Services OAuth,
// Foyer REST v2, and Foyer HTTP/2 Proto3 gRPC server for 100% offline unit & acceptance tests.
package mockfoyer

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type rawBytesCodec struct{}

func (rawBytesCodec) Marshal(v any) ([]byte, error) {
	if p, ok := v.(*[]byte); ok {
		return *p, nil
	}
	if b, ok := v.([]byte); ok {
		return b, nil
	}
	return nil, fmt.Errorf("unexpected type %T", v)
}

func (rawBytesCodec) Unmarshal(data []byte, v any) error {
	p, ok := v.(*[]byte)
	if !ok {
		return fmt.Errorf("unexpected target %T", v)
	}
	*p = append((*p)[:0], data...)
	return nil
}

func (rawBytesCodec) Name() string { return "proto" }

// Server holds mutable in-memory Google Wifi state exposed over real HTTP + HTTP/2 gRPC.
type Server struct {
	HTTPServer *httptest.Server
	GRPCServer *grpc.Server
	GRPCAddr   string

	mu           sync.Mutex
	Group        foyer.Group
	Stations     []foyer.Station
	Prefs        map[int]map[int]bool // selectorID -> categoryID -> enabled
	AuthCalls    int
	RPCHistory   []string
	ForceNext401 bool
}

// New starts a live loopback mock Foyer REST + OAuth + gRPC server.
func New() (*Server, error) {
	bFalse := false
	bTrue := true
	s := &Server{
		Group: foyer.Group{
			ID:             "grp-test-001",
			HgsStructureID: "struct-test-001",
			AccessPoints: []foyer.AccessPoint{
				{
					ID: "ap-root-001",
					AccessPointProperties: &foyer.APProps{
						IsGroupRoot:     true,
						IsBridged:       false,
						HardwareType:    "GOOGLE_WIFI",
						FirmwareVersion: "14150.376.32",
						IPAddress:       "192.168.86.1",
						OperatingMode:   "NAT",
					},
				},
			},
			GroupProperties: &foyer.GroupProps{
				WanProperties: &struct {
					IPAddress string `json:"ipAddress"`
				}{IPAddress: "198.51.100.42"},
			},
			GroupSettings: &foyer.GroupSettings{
				WlanSettings: &foyer.WlanSettings{PrimarySsid: "TestHomeWifi"},
				GuestWirelessSettings: &foyer.GuestWirelessSettings{
					Enabled:   false,
					GuestSsid: "TestGuest",
				},
				WanSettings: &foyer.WanSettings{
					DnsConfig:   &foyer.DNSConfig{DnsMode: "DNS_AUTOMATIC"},
					IPv6Enabled: false,
					UPnPEnabled: true,
				},
				LanSettings: &foyer.LanSettings{
					IPAddress:     "192.168.86.1",
					Netmask:       "255.255.255.0",
					DhcpPoolBegin: "192.168.86.20",
					DhcpPoolEnd:   "192.168.86.250",
				},
				Wpa3Settings:     &foyer.Wpa3Settings{Enabled: false},
				SpectrumSettings: &foyer.SpectrumSettings{Enable160Mhz: &bFalse},
				OtherSettings: &foyer.OtherSettings{
					LocalSpeedTestEnabled: &bFalse,
					MeshEnabled:           &bTrue,
					DataCollectionSettings: &foyer.DataCollectionSettings{
						BackgroundDataCollectionOptIn: &bTrue,
						AnonymousStatsOptIn:           &bFalse,
						NlosStatsOptIn:                &bFalse,
					},
				},
			},
		},
		Stations: []foyer.Station{
			{
				ID:             "st-proxmox-01",
				FriendlyName:   "proxmox",
				IPAddress:      "192.168.86.20",
				MacAddress:     "AA:BB:CC:DD:EE:01",
				Connected:      true,
				WirelessBand:   "WIRED",
				ConnectionType: "WIRED",
				AccessPointID:  "ap-root-001",
			},
			{
				ID:             "st-laptop-02",
				FriendlyName:   "work-laptop",
				IPAddress:      "192.168.86.35",
				MacAddress:     "AA:BB:CC:DD:EE:02",
				Connected:      true,
				WirelessBand:   "5GHZ",
				ConnectionType: "WIRELESS",
				AccessPointID:  "ap-root-001",
			},
		},
		Prefs: map[int]map[int]bool{
			82:  {919: false, 920: false, 921: false},
			84:  {1011: false, 1012: false},
			99:  {701: false, 702: false, 737: false, 941: true},
			115: {1264: false},
			142: {1588: false},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/auth", s.handleAuth)
	mux.HandleFunc("/v2/groups", s.handleGroups)
	mux.HandleFunc("/v2/groups/", s.handleGroupSub)
	mux.HandleFunc("/v2/operations/", s.handleOperation)
	s.HTTPServer = httptest.NewServer(mux)

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.HTTPServer.Close()
		return nil, err
	}
	s.GRPCAddr = lis.Addr().String()
	s.GRPCServer = grpc.NewServer(
		grpc.ForceServerCodec(rawBytesCodec{}),
		grpc.UnknownServiceHandler(s.handleGRPC),
	)
	go func() { _ = s.GRPCServer.Serve(lis) }()

	return s, nil
}

// Close shuts down the HTTP and gRPC servers.
func (s *Server) Close() {
	if s.GRPCServer != nil {
		s.GRPCServer.Stop()
	}
	if s.HTTPServer != nil {
		s.HTTPServer.Close()
	}
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Error=BadRequest", http.StatusBadRequest)
		return
	}
	if r.FormValue("EncryptedPasswd") == "" || r.FormValue("Email") == "" {
		http.Error(w, "Error=BadAuthentication", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	s.AuthCalls++
	callNum := s.AuthCalls
	s.mu.Unlock()

	exp := time.Now().Add(time.Hour).Unix()
	fmt.Fprintf(w, "Auth=mock-token-%d\nExpiry=%d\n", callNum, exp)
}

func (s *Server) checkBearer(w http.ResponseWriter, r *http.Request) bool {
	s.mu.Lock()
	if s.ForceNext401 {
		s.ForceNext401 = false
		s.mu.Unlock()
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}
	s.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer mock-token-") {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}
	return true
}

func (s *Server) handleGroups(w http.ResponseWriter, r *http.Request) {
	if !s.checkBearer(w, r) {
		return
	}
	s.mu.Lock()
	g := s.Group
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(foyer.GroupsResponse{Groups: []foyer.Group{g}})
}

func (s *Server) handleGroupSub(w http.ResponseWriter, r *http.Request) {
	if !s.checkBearer(w, r) {
		return
	}
	if strings.HasSuffix(r.URL.Path, "/stations") {
		s.mu.Lock()
		sts := append([]foyer.Station(nil), s.Stations...)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(foyer.StationsResponse{Stations: sts})
		return
	}
	http.NotFound(w, r)
}

func (s *Server) handleOperation(w http.ResponseWriter, r *http.Request) {
	if !s.checkBearer(w, r) {
		return
	}
	opID := strings.TrimPrefix(r.URL.Path, "/v2/operations/")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(foyer.OperationResponse{OperationID: opID, OperationState: "DONE"})
}

func opWrapperBytes(opID string) []byte {
	inner := foyer.AppendFieldString(nil, 1, opID, false)
	return foyer.AppendFieldBytes(nil, 1, inner, false)
}

func (s *Server) handleGRPC(_ any, stream grpc.ServerStream) error {
	method, ok := grpc.MethodFromServerStream(stream)
	if !ok {
		return status.Error(codes.Internal, "missing method")
	}
	md, _ := metadata.FromIncomingContext(stream.Context())
	authVals := md.Get("authorization")
	if len(authVals) == 0 || !strings.HasPrefix(authVals[0], "Bearer mock-token-") {
		return status.Error(codes.Unauthenticated, "missing bearer token")
	}

	var reqBytes []byte
	if err := stream.RecvMsg(&reqBytes); err != nil {
		return err
	}

	fields, err := foyer.DecodeFields(reqBytes)
	if err != nil {
		return status.Errorf(codes.InvalidArgument, "wire decode: %v", err)
	}

	s.mu.Lock()
	s.RPCHistory = append(s.RPCHistory, method)
	respBytes, rpcErr := s.applyRPCLocked(method, fields)
	s.mu.Unlock()
	if rpcErr != nil {
		return rpcErr
	}
	return stream.SendMsg(&respBytes)
}

func (s *Server) applyRPCLocked(method string, fields []foyer.WireField) ([]byte, error) {
	gs := s.Group.GroupSettings
	switch method {
	case foyer.MethodUpdateDNS:
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				mode := "DNS_AUTOMATIC"
				var v4, v6 []string
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						switch sf.Varint {
						case 2:
							mode = "DNS_ISP"
						case 3:
							mode = "DNS_CUSTOM"
						}
					case 2:
						v4 = append(v4, string(sf.Bytes))
					case 3:
						v6 = append(v6, string(sf.Bytes))
					}
				}
				gs.WanSettings.DnsConfig = &foyer.DNSConfig{
					DnsMode:     mode,
					Servers:     v4,
					IPv4Servers: v4,
					IPv6Servers: v6,
				}
			}
		}
		return opWrapperBytes("op-dns-1"), nil

	case foyer.MethodUpdateStationStaticIP:
		var sid, ip string
		var remove bool
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					if sf.Number == 1 {
						sid = string(sf.Bytes)
					} else if sf.Number == 2 {
						ip = string(sf.Bytes)
					}
				}
			} else if f.Number == 3 && f.WireType == 0 {
				remove = f.Varint != 0
			}
		}
		var next []foyer.StaticIPMapping
		for _, m := range gs.LanSettings.StaticIPMappings {
			if m.StationID != sid {
				next = append(next, m)
			}
		}
		if !remove {
			next = append(next, foyer.StaticIPMapping{StationID: sid, IPAddress: ip})
		}
		gs.LanSettings.StaticIPMappings = next
		return opWrapperBytes("op-static-1"), nil

	case foyer.MethodCreatePortForwarding:
		var ws, we, ls int
		var tcp, udp bool
		var ip string
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						ws = int(sf.Varint)
					case 2:
						we = int(sf.Varint)
					case 3:
						ls = int(sf.Varint)
					case 4:
						tcp = sf.Varint != 0
					case 5:
						udp = sf.Varint != 0
					case 6:
						ip = string(sf.Bytes)
					}
				}
			}
		}
		sid := ""
		for _, st := range s.Stations {
			if st.IPAddress == ip {
				sid = st.ID
				break
			}
		}
		if sid == "" {
			for _, m := range gs.LanSettings.StaticIPMappings {
				if m.IPAddress == ip {
					sid = m.StationID
					break
				}
			}
		}
		gs.LanSettings.PortForwardingMappings = append(gs.LanSettings.PortForwardingMappings, foyer.PortForwardMapping{
			StationID:    sid,
			IPAddress:    ip,
			WanStartPort: ws,
			WanEndPort:   we,
			LanStartPort: ls,
			Protocol:     foyer.NormalizeProtocol("", tcp, udp),
			ForwardTCP:   tcp,
			ForwardUDP:   udp,
			IPv6:         false,
		})
		return opWrapperBytes("op-pf-1"), nil

	case foyer.MethodCreateExposedPort:
		var sid string
		var sp, ep int
		var tcp, udp bool
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						sid = string(sf.Bytes)
					case 3:
						sp = int(sf.Varint)
					case 4:
						ep = int(sf.Varint)
					case 6:
						tcp = sf.Varint != 0
					case 7:
						udp = sf.Varint != 0
					}
				}
			}
		}
		gs.LanSettings.ExposedPorts = append(gs.LanSettings.ExposedPorts, foyer.PortForwardMapping{
			StationID:  sid,
			StartPort:  sp,
			EndPort:    ep,
			Protocol:   foyer.NormalizeProtocol("", tcp, udp),
			ForwardTCP: tcp,
			ForwardUDP: udp,
			IPv6:       true,
		})
		return opWrapperBytes("op-v6-1"), nil

	case foyer.MethodDeleteExposedPort:
		var sid string
		var ipVer, sp, ep int
		var tcp, udp bool
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						sid = string(sf.Bytes)
					case 2:
						ipVer = int(sf.Varint)
					case 3:
						sp = int(sf.Varint)
					case 4:
						ep = int(sf.Varint)
					case 6:
						tcp = sf.Varint != 0
					case 7:
						udp = sf.Varint != 0
					}
				}
			}
		}
		proto := foyer.NormalizeProtocol("", tcp, udp)
		if ipVer == 2 {
			var next []foyer.PortForwardMapping
			for _, m := range gs.LanSettings.ExposedPorts {
				if !(m.StationID == sid && m.StartPort == sp && m.EndPort == ep && m.Protocol == proto) {
					next = append(next, m)
				}
			}
			gs.LanSettings.ExposedPorts = next
		} else {
			var next []foyer.PortForwardMapping
			for _, m := range gs.LanSettings.PortForwardingMappings {
				if !(m.StationID == sid && m.WanStartPort == sp && m.WanEndPort == ep && m.Protocol == proto) {
					next = append(next, m)
				}
			}
			gs.LanSettings.PortForwardingMappings = next
		}
		return opWrapperBytes("op-delpf-1"), nil

	case foyer.MethodUpdateIPv6:
		val := false
		for _, f := range fields {
			if f.Number == 2 {
				val = f.Varint != 0
			}
		}
		gs.WanSettings.IPv6Enabled = val
		return opWrapperBytes("op-ipv6-1"), nil

	case foyer.MethodUpdateUPnP:
		val := false
		for _, f := range fields {
			if f.Number == 2 {
				val = f.Varint != 0
			}
		}
		gs.WanSettings.UPnPEnabled = val
		return opWrapperBytes("op-upnp-1"), nil

	case foyer.MethodUpdateWPA3:
		val := false
		for _, f := range fields {
			if f.Number == 2 {
				val = f.Varint != 0
			}
		}
		gs.Wpa3Settings.Enabled = val
		return nil, nil

	case foyer.MethodUpdateSpectrumConfig:
		val := false
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					if sf.Number == 1 {
						val = sf.Varint != 0
					}
				}
			}
		}
		gs.SpectrumSettings.Enable160Mhz = &val
		return nil, nil

	case foyer.MethodUpdateBridgeMode:
		val := false
		for _, f := range fields {
			if f.Number == 2 {
				val = f.Varint != 0
			}
		}
		s.Group.AccessPoints[0].AccessPointProperties.IsBridged = val
		return opWrapperBytes("op-bridge-1"), nil

	case foyer.MethodUpdateMeshNetwork:
		t := true
		gs.OtherSettings.MeshEnabled = &t
		return opWrapperBytes("op-mesh-1"), nil

	case foyer.MethodEnableLocalSpeedTest:
		t := true
		gs.OtherSettings.LocalSpeedTestEnabled = &t
		return opWrapperBytes("op-lst-1"), nil

	case foyer.MethodUpdateLANAddresses:
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						gs.LanSettings.IPAddress = string(sf.Bytes)
					case 2:
						gs.LanSettings.Netmask = string(sf.Bytes)
					case 3:
						gs.LanSettings.DhcpPoolBegin = string(sf.Bytes)
					case 4:
						gs.LanSettings.DhcpPoolEnd = string(sf.Bytes)
					}
				}
			}
		}
		return opWrapperBytes("op-lan-1"), nil

	case foyer.MethodUpdateGuestWiFi:
		enabled := false
		var ssid string
		var shared []string
		for _, f := range fields {
			switch f.Number {
			case 2:
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					if sf.Number == 1 {
						enabled = sf.Varint != 0
					}
				}
			case 3:
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					if sf.Number == 1 {
						ssid = string(sf.Bytes)
					}
				}
			case 4:
				shared = append(shared, string(f.Bytes))
			}
		}
		gs.GuestWirelessSettings.Enabled = enabled
		if ssid != "" {
			gs.GuestWirelessSettings.GuestSsid = ssid
		}
		gs.GuestWirelessSettings.SharedStationIDs = shared
		return opWrapperBytes("op-guest-1"), nil

	case foyer.MethodUpdateDataCollection:
		var anon, cloud, nlos bool
		var paths []string
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					switch sf.Number {
					case 1:
						anon = sf.Varint != 0
					case 2:
						cloud = sf.Varint != 0
					case 3:
						nlos = sf.Varint != 0
					}
				}
			} else if f.Number == 3 && f.WireType == 2 {
				inner, _ := foyer.DecodeFields(f.Bytes)
				for _, sf := range inner {
					if sf.Number == 1 {
						paths = append(paths, string(sf.Bytes))
					}
				}
			}
		}
		dc := gs.OtherSettings.DataCollectionSettings
		for _, p := range paths {
			switch {
			case strings.Contains(p, "background_data_collection"):
				v := cloud
				dc.BackgroundDataCollectionOptIn = &v
			case strings.Contains(p, "anonymous_stats"):
				v := anon
				dc.AnonymousStatsOptIn = &v
			case strings.Contains(p, "nlos_stats"):
				v := nlos
				dc.NlosStatsOptIn = &v
			}
		}
		return opWrapperBytes("op-dc-1"), nil

	case foyer.MethodUpdateStationName:
		var sid, name string
		for _, f := range fields {
			if f.Number == 2 {
				sid = string(f.Bytes)
			} else if f.Number == 3 {
				name = string(f.Bytes)
			}
		}
		for i := range s.Stations {
			if s.Stations[i].ID == sid {
				s.Stations[i].FriendlyName = name
			}
		}
		return nil, nil

	case foyer.MethodGetUserPreferences:
		var selID int
		for _, f := range fields {
			if f.Number == 2 {
				selID = int(f.Varint)
			}
		}
		return s.encodePrefsRespLocked(selID), nil

	case foyer.MethodSetUserPreferences:
		var selID int
		for _, f := range fields {
			if f.Number == 4 {
				selID = int(f.Varint)
			}
		}
		if s.Prefs[selID] == nil {
			s.Prefs[selID] = make(map[int]bool)
		}
		for _, f := range fields {
			if f.Number == 2 && f.WireType == 2 {
				bcll, _ := foyer.DecodeFields(f.Bytes)
				var catID int
				var enabled bool
				for _, sf := range bcll {
					if sf.Number == 1 {
						bcli, _ := foyer.DecodeFields(sf.Bytes)
						for _, cf := range bcli {
							if cf.Number == 2 {
								catID = int(cf.Varint)
							}
						}
					} else if sf.Number == 2 {
						bclm, _ := foyer.DecodeFields(sf.Bytes)
						for _, vf := range bclm {
							if vf.Number == 1 {
								enabled = vf.Varint == 1
							}
						}
					}
				}
				if catID > 0 {
					s.Prefs[selID][catID] = enabled
				}
			}
		}
		return s.encodePrefsRespLocked(selID), nil
	}
	return nil, status.Errorf(codes.Unimplemented, "mock does not handle %s", method)
}

func (s *Server) encodePrefsRespLocked(selID int) []byte {
	cats := s.Prefs[selID]
	var out []byte
	for catID, enabled := range cats {
		bcli := foyer.AppendFieldVarint(nil, 2, uint64(catID), false)
		tv := uint64(2)
		if enabled {
			tv = 1
		}
		bclm := foyer.AppendFieldVarint(nil, 1, tv, false)
		var bclk []byte
		bclk = foyer.AppendFieldBytes(bclk, 1, bcli, false)
		bclk = foyer.AppendFieldBytes(bclk, 2, bclm, false)
		bclk = foyer.AppendFieldString(bclk, 3, fmt.Sprintf("Pref %d", catID), false)
		out = foyer.AppendFieldBytes(out, 1, bclk, false)
	}
	return out
}
