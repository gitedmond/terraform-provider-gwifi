// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer/mockfoyer"
)

func TestLoadCredentialsPrecedence(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	raw, _ := json.Marshal(foyer.Credentials{
		Email:       "file@example.com",
		MasterToken: "aas_et/file",
		AndroidID:   "1111222233334444",
		GroupID:     "grp-file",
	})
	if err := os.WriteFile(cfgPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GWIFI_EMAIL", "env@example.com")
	t.Setenv("GWIFI_GROUP_ID", "grp-env")

	creds, err := foyer.LoadCredentials(foyer.Credentials{GroupID: "grp-explicit"}, cfgPath)
	if err != nil {
		t.Fatalf("LoadCredentials: %v", err)
	}
	if creds.Email != "env@example.com" {
		t.Fatalf("expected env email, got %q", creds.Email)
	}
	if creds.MasterToken != "aas_et/file" {
		t.Fatalf("expected file master_token, got %q", creds.MasterToken)
	}
	if creds.GroupID != "grp-explicit" {
		t.Fatalf("expected explicit group_id, got %q", creds.GroupID)
	}
}

func TestClientTokenCacheRefreshAndConcurrentWrites(t *testing.T) {
	srv, err := mockfoyer.New()
	if err != nil {
		t.Fatalf("mockfoyer.New: %v", err)
	}
	defer srv.Close()

	client := foyer.NewClient(foyer.ClientConfig{
		Credentials: foyer.Credentials{
			Email:       "user@example.com",
			MasterToken: "aas_et/mock",
			AndroidID:   "abcdef0123456789",
		},
		APIBaseURL:   srv.HTTPServer.URL + "/v2",
		GRPCTarget:   srv.GRPCAddr,
		AuthURL:      srv.HTTPServer.URL + "/auth",
		InsecureGRPC: true,
		PollInterval: 5 * time.Millisecond,
	})

	ctx := context.Background()
	gid, err := client.ResolveGroupID(ctx)
	if err != nil || gid != "grp-test-001" {
		t.Fatalf("ResolveGroupID got (%q, %v)", gid, err)
	}

	// Force a 401 on the next REST call to prove automatic token refresh succeeds.
	srv.ForceNext401 = true
	if _, err := client.GetStations(ctx); err != nil {
		t.Fatalf("GetStations after 401 refresh: %v", err)
	}
	if srv.AuthCalls < 2 {
		t.Fatalf("expected at least 2 auth calls after forced 401, got %d", srv.AuthCalls)
	}

	// Fire concurrent writes to verify writeMu serialization under -race.
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	wg.Add(4)
	go func() { defer wg.Done(); errs <- client.SetIPv6(ctx, true) }()
	go func() { defer wg.Done(); errs <- client.SetUPnP(ctx, false) }()
	go func() { defer wg.Done(); errs <- client.SetWPA3(ctx, true) }()
	go func() { defer wg.Done(); errs <- client.Set160MHz(ctx, true) }()
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatalf("concurrent write failed: %v", e)
		}
	}

	g, err := client.GetGroup(ctx)
	if err != nil {
		t.Fatalf("GetGroup: %v", err)
	}
	if !g.GroupSettings.WanSettings.IPv6Enabled || g.GroupSettings.WanSettings.UPnPEnabled || !g.GroupSettings.Wpa3Settings.Enabled {
		t.Fatalf("expected updated flags, got ipv6=%v upnp=%v wpa3=%v",
			g.GroupSettings.WanSettings.IPv6Enabled,
			g.GroupSettings.WanSettings.UPnPEnabled,
			g.GroupSettings.Wpa3Settings.Enabled,
		)
	}
}
