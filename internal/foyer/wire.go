// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer

import (
	"encoding/hex"
	"fmt"
	"unicode/utf8"
)

// WireField represents a single decoded Proto3 wire field.
type WireField struct {
	Number   uint64
	WireType uint64
	Varint   uint64
	Bytes    []byte
}

// AppendVarint appends a base-128 protobuf varint to dst.
func AppendVarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

// AppendFieldVarint appends a varint field (wire type 0), omitting 0 unless emitDefault is true.
func AppendFieldVarint(dst []byte, fieldNum uint64, v uint64, emitDefault bool) []byte {
	if v == 0 && !emitDefault {
		return dst
	}
	dst = AppendVarint(dst, (fieldNum<<3)|0)
	return AppendVarint(dst, v)
}

// AppendFieldBool appends a bool field (wire type 0).
func AppendFieldBool(dst []byte, fieldNum uint64, v bool) []byte {
	if !v {
		return dst
	}
	return AppendFieldVarint(dst, fieldNum, 1, false)
}

// AppendFieldBytes appends a length-delimited field (wire type 2).
func AppendFieldBytes(dst []byte, fieldNum uint64, val []byte, emitEmpty bool) []byte {
	if len(val) == 0 && !emitEmpty {
		return dst
	}
	dst = AppendVarint(dst, (fieldNum<<3)|2)
	dst = AppendVarint(dst, uint64(len(val)))
	return append(dst, val...)
}

// AppendFieldString appends a UTF-8 string field (wire type 2).
func AppendFieldString(dst []byte, fieldNum uint64, val string, emitEmpty bool) []byte {
	if val == "" && !emitEmpty {
		return dst
	}
	return AppendFieldBytes(dst, fieldNum, []byte(val), emitEmpty)
}

// AppendRepeatedString appends each element as a separate length-delimited field.
func AppendRepeatedString(dst []byte, fieldNum uint64, vals []string) []byte {
	for _, item := range vals {
		dst = AppendFieldBytes(dst, fieldNum, []byte(item), true)
	}
	return dst
}

// EncodeBoolValue encodes google.protobuf.BoolValue (#1 bool value).
func EncodeBoolValue(v bool) []byte {
	return AppendFieldBool(nil, 1, v)
}

// EncodeFieldMask encodes google.protobuf.FieldMask (#1 repeated string paths).
func EncodeFieldMask(paths []string) []byte {
	return AppendRepeatedString(nil, 1, paths)
}

func decodeVarint(data []byte, offset int) (uint64, int, error) {
	var res uint64
	var shift uint
	for {
		if offset >= len(data) {
			return 0, offset, fmt.Errorf("truncated varint")
		}
		b := data[offset]
		offset++
		res |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			return res, offset, nil
		}
		shift += 7
		if shift > 70 {
			return 0, offset, fmt.Errorf("varint overflow")
		}
	}
}

// DecodeFields parses raw protobuf wire bytes into a sequence of WireField entries.
func DecodeFields(data []byte) ([]WireField, error) {
	var fields []WireField
	off := 0
	for off < len(data) {
		tag, next, err := decodeVarint(data, off)
		if err != nil {
			return nil, err
		}
		off = next
		fnum := tag >> 3
		wtype := tag & 0x07
		switch wtype {
		case 0:
			v, next2, err := decodeVarint(data, off)
			if err != nil {
				return nil, err
			}
			off = next2
			fields = append(fields, WireField{Number: fnum, WireType: 0, Varint: v})
		case 1:
			if off+8 > len(data) {
				return nil, fmt.Errorf("truncated 64-bit field %d", fnum)
			}
			b := append([]byte(nil), data[off:off+8]...)
			off += 8
			fields = append(fields, WireField{Number: fnum, WireType: 1, Bytes: b})
		case 2:
			l, next2, err := decodeVarint(data, off)
			if err != nil {
				return nil, err
			}
			off = next2
			if off+int(l) > len(data) {
				return nil, fmt.Errorf("truncated bytes field %d", fnum)
			}
			b := append([]byte(nil), data[off:off+int(l)]...)
			off += int(l)
			fields = append(fields, WireField{Number: fnum, WireType: 2, Bytes: b})
		case 5:
			if off+4 > len(data) {
				return nil, fmt.Errorf("truncated 32-bit field %d", fnum)
			}
			b := append([]byte(nil), data[off:off+4]...)
			off += 4
			fields = append(fields, WireField{Number: fnum, WireType: 5, Bytes: b})
		default:
			return nil, fmt.Errorf("unsupported wire type %d on field %d", wtype, fnum)
		}
	}
	return fields, nil
}

// --- Exact Foyer gRPC request encoders (verified bit-for-bit against gwifi/settings.py) ---

// EncodeUpdateDNSRequest encodes NetworkSettingsService/UpdateDns.
func EncodeUpdateDNSRequest(groupID string, modeCode int, ipv4, ipv6 []string) []byte {
	var cfg []byte
	cfg = AppendFieldVarint(cfg, 1, uint64(modeCode), false)
	cfg = AppendRepeatedString(cfg, 2, ipv4)
	cfg = AppendRepeatedString(cfg, 3, ipv6)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, cfg, false)
	return out
}

// EncodeCreatePortForwardingRequest encodes NetworkSettingsService/CreatePortForwarding (IPv4).
func EncodeCreatePortForwardingRequest(groupID, ip string, wanStart, wanEnd, lanStart int, tcp, udp bool) []byte {
	var rule []byte
	rule = AppendFieldVarint(rule, 1, uint64(wanStart), false)
	rule = AppendFieldVarint(rule, 2, uint64(wanEnd), false)
	rule = AppendFieldVarint(rule, 3, uint64(lanStart), false)
	rule = AppendFieldBool(rule, 4, tcp)
	rule = AppendFieldBool(rule, 5, udp)
	rule = AppendFieldString(rule, 6, ip, false)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, rule, false)
	return out
}

// EncodeCreateExposedPortIPv6Request encodes NetworkSettingsService/CreateExposedPort (IPv6).
func EncodeCreateExposedPortIPv6Request(groupID, stationID string, startPort, endPort int, tcp, udp bool) []byte {
	var exposed []byte
	exposed = AppendFieldString(exposed, 1, stationID, false)
	exposed = AppendFieldVarint(exposed, 2, 2, false) // IPv6
	exposed = AppendFieldVarint(exposed, 3, uint64(startPort), false)
	exposed = AppendFieldVarint(exposed, 4, uint64(endPort), false)
	exposed = AppendFieldBool(exposed, 6, tcp)
	exposed = AppendFieldBool(exposed, 7, udp)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, exposed, false)
	return out
}

// EncodeDeleteExposedPortRequest encodes NetworkSettingsService/DeleteExposedPort (IPv4 or IPv6).
func EncodeDeleteExposedPortRequest(groupID, stationID string, startPort, endPort, lanStart int, tcp, udp, ipv6 bool) []byte {
	ipVersion := uint64(1)
	if ipv6 {
		ipVersion = 2
	}
	var exposed []byte
	exposed = AppendFieldString(exposed, 1, stationID, false)
	exposed = AppendFieldVarint(exposed, 2, ipVersion, false)
	exposed = AppendFieldVarint(exposed, 3, uint64(startPort), false)
	exposed = AppendFieldVarint(exposed, 4, uint64(endPort), false)
	if !ipv6 {
		ls := lanStart
		if ls == 0 {
			ls = startPort
		}
		exposed = AppendFieldVarint(exposed, 5, uint64(ls), false)
	}
	exposed = AppendFieldBool(exposed, 6, tcp)
	exposed = AppendFieldBool(exposed, 7, udp)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, exposed, false)
	return out
}

// EncodeUpdateStationStaticIPRequest encodes StationsService/UpdateStationStaticIp.
func EncodeUpdateStationStaticIPRequest(groupID, stationID, ip string, remove bool) []byte {
	var res []byte
	res = AppendFieldString(res, 1, stationID, false)
	if !remove {
		res = AppendFieldString(res, 2, ip, false)
	}
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, res, false)
	out = AppendFieldBool(out, 3, remove)
	return out
}

// EncodeBoolToggleRequest encodes #1 string id, #2 bool enabled (IPv6, UPnP, WPA3, BridgeMode).
func EncodeBoolToggleRequest(id string, enabled bool) []byte {
	var out []byte
	out = AppendFieldString(out, 1, id, false)
	out = AppendFieldBool(out, 2, enabled)
	return out
}

// EncodeGroupIDRequest encodes #1 string id (UpdateMeshNetwork, EnableLocalSpeedTest).
func EncodeGroupIDRequest(id string) []byte {
	return AppendFieldString(nil, 1, id, false)
}

// EncodeUpdateSpectrumConfigRequest encodes NetworkSettingsService/UpdateSpectrumConfig.
func EncodeUpdateSpectrumConfigRequest(groupID string, enable160MHz bool) []byte {
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, EncodeBoolValue(enable160MHz), true)
	return out
}

// EncodeUpdateLanAddressesRequest encodes NetworkSettingsService/UpdateLanAddresses.
func EncodeUpdateLanAddressesRequest(groupID, ip, netmask, dhcpBegin, dhcpEnd string) []byte {
	var lan []byte
	lan = AppendFieldString(lan, 1, ip, false)
	lan = AppendFieldString(lan, 2, netmask, false)
	lan = AppendFieldString(lan, 3, dhcpBegin, false)
	lan = AppendFieldString(lan, 4, dhcpEnd, false)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, lan, false)
	return out
}

// EncodeUpdateGuestWiFiRequest encodes NetworkSettingsService/UpdateGuestWirelessConfig.
func EncodeUpdateGuestWiFiRequest(groupID string, enabled bool, ssid, psk string, sharedStationIDs []string) []byte {
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, EncodeBoolValue(enabled), true)
	if enabled || ssid != "" || psk != "" {
		var wlan []byte
		wlan = AppendFieldString(wlan, 1, ssid, false)
		wlan = AppendFieldString(wlan, 2, psk, false)
		out = AppendFieldBytes(out, 3, wlan, true)
	}
	out = AppendRepeatedString(out, 4, sharedStationIDs)
	return out
}

// EncodeUpdateStationNameRequest encodes StationsService/UpdateStationName.
func EncodeUpdateStationNameRequest(groupID, stationID, friendlyName string) []byte {
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldString(out, 2, stationID, false)
	out = AppendFieldString(out, 3, friendlyName, false)
	return out
}

// EncodeUpdateDataCollectionRequest encodes UtilityService/UpdateDataCollection.
func EncodeUpdateDataCollectionRequest(groupID string, cloudServices, anonymousStats, nlosStats *bool) []byte {
	var maskPaths []string
	var anonVal, cloudVal, nlosVal bool
	if cloudServices != nil {
		cloudVal = *cloudServices
		maskPaths = append(maskPaths, "data_collection_settings.background_data_collection_opt_in")
	}
	if anonymousStats != nil {
		anonVal = *anonymousStats
		maskPaths = append(maskPaths, "data_collection_settings.anonymous_stats_opt_in")
	}
	if nlosStats != nil {
		nlosVal = *nlosStats
		maskPaths = append(maskPaths, "data_collection_settings.nlos_stats_opt_in")
	}
	var dc []byte
	dc = AppendFieldBool(dc, 1, anonVal)
	dc = AppendFieldBool(dc, 2, cloudVal)
	dc = AppendFieldBool(dc, 3, nlosVal)
	var out []byte
	out = AppendFieldString(out, 1, groupID, false)
	out = AppendFieldBytes(out, 2, dc, true)
	out = AppendFieldBytes(out, 3, EncodeFieldMask(maskPaths), false)
	return out
}

// EncodeGetUserPreferencesRequest encodes UsersService/GetUserPreferences (bcbx).
func EncodeGetUserPreferencesRequest(structureID string, selector int) []byte {
	var out []byte
	out = AppendFieldString(out, 1, structureID, false)
	out = AppendFieldVarint(out, 2, uint64(selector), false)
	out = AppendFieldBytes(out, 3, AppendFieldString(nil, 1, structureID, false), false)
	return out
}

// EncodeSetUserPreferencesRequest encodes UsersService/SetUserPreferences (bcch).
func EncodeSetUserPreferencesRequest(structureID string, selector int, updates []PreferenceUpdate) ([]byte, error) {
	var out []byte
	out = AppendFieldString(out, 1, structureID, false)
	for _, upd := range updates {
		var bcli []byte
		if upd.BcliHex != "" {
			var err error
			bcli, err = hex.DecodeString(upd.BcliHex)
			if err != nil {
				return nil, fmt.Errorf("invalid bcli_hex: %w", err)
			}
		} else {
			bcli = AppendFieldVarint(nil, 2, uint64(upd.CategoryID), false)
		}
		toggleVal := uint64(2) // OFF
		if upd.Enabled {
			toggleVal = 1 // ON
		}
		bclm := AppendFieldVarint(nil, 1, toggleVal, false)
		var bcll []byte
		bcll = AppendFieldBytes(bcll, 1, bcli, false)
		bcll = AppendFieldBytes(bcll, 2, bclm, false)
		out = AppendFieldBytes(out, 2, bcll, false)
	}
	out = AppendFieldVarint(out, 4, uint64(selector), false)
	out = AppendFieldBytes(out, 5, AppendFieldString(nil, 1, structureID, false), false)
	return out, nil
}

// --- Response decoders ---

// ParseOperationID extracts the operation ID from a standard Foyer OperationWrapper response.
func ParseOperationID(resp []byte) string {
	fields, err := DecodeFields(resp)
	if err != nil {
		return ""
	}
	for _, f := range fields {
		if f.Number == 1 && f.WireType == 2 {
			inner, ierr := DecodeFields(f.Bytes)
			if ierr != nil {
				continue
			}
			for _, sf := range inner {
				if sf.Number == 1 && sf.WireType == 2 {
					return string(sf.Bytes)
				}
			}
		}
	}
	return ""
}

func decodeBclkNode(raw []byte, flat *[]PreferenceItem) {
	fields, err := DecodeFields(raw)
	if err != nil {
		return
	}
	item := PreferenceItem{ValueType: "none"}
	for _, f := range fields {
		switch {
		case f.Number == 1 && f.WireType == 2:
			item.BcliHex = hex.EncodeToString(f.Bytes)
			if inner, ierr := DecodeFields(f.Bytes); ierr == nil {
				for _, sf := range inner {
					if sf.Number == 2 && sf.WireType == 0 {
						item.CategoryID = int(sf.Varint)
					}
				}
			}
		case f.Number == 2 && f.WireType == 2:
			if inner, ierr := DecodeFields(f.Bytes); ierr == nil {
				for _, sf := range inner {
					switch {
					case sf.Number == 1 && sf.WireType == 0:
						item.ValueType = "toggle"
						if sf.Varint == 1 {
							b := true
							item.Enabled = &b
						} else if sf.Varint == 2 {
							b := false
							item.Enabled = &b
						}
					case sf.Number == 2 && sf.WireType == 0:
						item.ValueType = "int"
						v := int64(sf.Varint)
						item.IntValue = &v
					case sf.Number == 3 && sf.WireType == 2:
						item.ValueType = "str"
						s := string(sf.Bytes)
						item.StrValue = &s
					}
				}
			}
		case f.Number == 3 && f.WireType == 2:
			item.Title = string(f.Bytes)
		case f.Number == 4 && f.WireType == 2:
			if utf8.Valid(f.Bytes) {
				item.Description = string(f.Bytes)
			}
		case f.Number == 6 && f.WireType == 2:
			decodeBclkNode(f.Bytes, flat)
		}
	}
	if item.ValueType != "none" && item.CategoryID > 0 {
		*flat = append(*flat, item)
	}
}

// ParseUserPreferencesResponse parses UsersService/GetUserPreferences response (bcby).
func ParseUserPreferencesResponse(resp []byte) []PreferenceItem {
	fields, err := DecodeFields(resp)
	if err != nil {
		return nil
	}
	var flat []PreferenceItem
	for _, f := range fields {
		if f.Number == 1 && f.WireType == 2 {
			decodeBclkNode(f.Bytes, &flat)
		}
	}
	return flat
}

// ParseSetUserPreferencesResponse parses UsersService/SetUserPreferences response (bcci).
func ParseSetUserPreferencesResponse(resp []byte) ([]PreferenceItem, string) {
	fields, err := DecodeFields(resp)
	if err != nil {
		return nil, ""
	}
	var flat []PreferenceItem
	var errMsg string
	for _, f := range fields {
		switch {
		case f.Number == 1 && f.WireType == 2:
			decodeBclkNode(f.Bytes, &flat)
		case f.Number == 2 && f.WireType == 2:
			if inner, ierr := DecodeFields(f.Bytes); ierr == nil {
				for _, sf := range inner {
					if sf.Number == 4 && sf.WireType == 2 {
						errMsg = string(sf.Bytes)
					}
				}
			}
		}
	}
	return flat, errMsg
}
