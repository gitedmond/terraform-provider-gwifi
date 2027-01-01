// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer

import (
	"encoding/hex"
	"testing"
)

func TestWireEncodersGoldenMatchGwifi(t *testing.T) {
	// UpdateDns: group="g1", mode=custom(3), ipv4=["1.1.1.1"]
	dnsBytes := EncodeUpdateDNSRequest("g1", 3, []string{"1.1.1.1"}, nil)
	fields, err := DecodeFields(dnsBytes)
	if err != nil {
		t.Fatalf("DecodeFields: %v", err)
	}
	if len(fields) != 2 || string(fields[0].Bytes) != "g1" {
		t.Fatalf("unexpected UpdateDns top-level fields: %+v", fields)
	}
	inner, err := DecodeFields(fields[1].Bytes)
	if err != nil || len(inner) != 2 || inner[0].Varint != 3 || string(inner[1].Bytes) != "1.1.1.1" {
		t.Fatalf("unexpected UpdateDns inner fields: %+v (err=%v)", inner, err)
	}

	// CreatePortForwarding: group="g1", ip="192.168.86.20", 51820..51820 -> 51820, udp only
	pfBytes := EncodeCreatePortForwardingRequest("g1", "192.168.86.20", 51820, 51820, 51820, false, true)
	pfTop, err := DecodeFields(pfBytes)
	if err != nil || len(pfTop) != 2 {
		t.Fatalf("DecodeFields PF: %v", err)
	}
	pfRule, err := DecodeFields(pfTop[1].Bytes)
	if err != nil || len(pfRule) != 5 {
		t.Fatalf("expected 5 fields (tcp omitted as false), got %d: %+v", len(pfRule), pfRule)
	}
	if pfRule[0].Varint != 51820 || pfRule[3].Number != 5 || pfRule[3].Varint != 1 || string(pfRule[4].Bytes) != "192.168.86.20" {
		t.Fatalf("unexpected PF rule wire layout: %+v", pfRule)
	}

	// GetUserPreferences (bcbx): #1 struct, #2 selector, #3 bawf(#1 struct)
	getPref := EncodeGetUserPreferencesRequest("struct-1", 82)
	gpFields, err := DecodeFields(getPref)
	if err != nil || len(gpFields) != 3 {
		t.Fatalf("unexpected GetUserPreferences fields: %+v (err=%v)", gpFields, err)
	}
	if string(gpFields[0].Bytes) != "struct-1" || gpFields[1].Varint != 82 {
		t.Fatalf("wrong GetUserPreferences values: %+v", gpFields)
	}
	bawf, _ := DecodeFields(gpFields[2].Bytes)
	if len(bawf) != 1 || string(bawf[0].Bytes) != "struct-1" {
		t.Fatalf("wrong bawf wrapper: %+v", bawf)
	}

	// SetUserPreferences (bcch): #1 struct, #2 bcll(#1 bcli, #2 bclm(#1=1 ON)), #4 selector, #5 bawf
	setPref, err := EncodeSetUserPreferencesRequest("struct-1", 99, []PreferenceUpdate{
		{CategoryID: 701, Enabled: true},
	})
	if err != nil {
		t.Fatalf("EncodeSetUserPreferencesRequest: %v", err)
	}
	spFields, err := DecodeFields(setPref)
	if err != nil || len(spFields) != 4 {
		t.Fatalf("unexpected SetUserPreferences fields: %+v (err=%v)", spFields, err)
	}
	if spFields[2].Number != 4 || spFields[2].Varint != 99 || spFields[3].Number != 5 {
		t.Fatalf("unexpected SetUserPreferences selector/bawf: %+v", spFields)
	}

	// ParseOperationID round-trip
	opRaw := AppendFieldBytes(nil, 1, AppendFieldString(nil, 1, "op-xyz-99", false), false)
	if got := ParseOperationID(opRaw); got != "op-xyz-99" {
		t.Fatalf("ParseOperationID got %q, want op-xyz-99", got)
	}

	// ParseUserPreferencesResponse with nested bclk children
	bcli := AppendFieldVarint(nil, 2, 919, false)
	bclm := AppendFieldVarint(nil, 1, 1, false)
	child := AppendFieldBytes(nil, 1, bcli, false)
	child = AppendFieldBytes(child, 2, bclm, false)
	child = AppendFieldString(child, 3, "Video conferencing", false)
	root := AppendFieldBytes(nil, 6, child, false)
	resp := AppendFieldBytes(nil, 1, root, false)
	items := ParseUserPreferencesResponse(resp)
	if len(items) != 1 || items[0].CategoryID != 919 || items[0].Enabled == nil || !*items[0].Enabled {
		t.Fatalf("unexpected parsed preferences: %+v", items)
	}
	if items[0].BcliHex != hex.EncodeToString(bcli) {
		t.Fatalf("bcli_hex mismatch: got %q want %q", items[0].BcliHex, hex.EncodeToString(bcli))
	}
}
