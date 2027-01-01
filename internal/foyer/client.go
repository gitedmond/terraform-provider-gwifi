// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// rawBytesCodec sends and receives pre-encoded Proto3 wire bytes directly over gRPC.
type rawBytesCodec struct{}

func (rawBytesCodec) Marshal(v any) ([]byte, error) {
	b, ok := v.(*[]byte)
	if ok {
		return *b, nil
	}
	raw, ok := v.([]byte)
	if ok {
		return raw, nil
	}
	return nil, fmt.Errorf("rawBytesCodec expects []byte, got %T", v)
}

func (rawBytesCodec) Unmarshal(data []byte, v any) error {
	dst, ok := v.(*[]byte)
	if !ok {
		return fmt.Errorf("rawBytesCodec expects *[]byte, got %T", v)
	}
	*dst = append((*dst)[:0], data...)
	return nil
}

func (rawBytesCodec) Name() string { return "proto" }

// ClientConfig configures a production or mock-tested Foyer client.
type ClientConfig struct {
	Credentials  Credentials
	APIBaseURL   string
	GRPCTarget   string
	AuthURL      string
	InsecureGRPC bool
	PollInterval time.Duration
	MaxPolls     int
	HTTPClient   *http.Client
}

// Client talks to Google Home Foyer REST v2 and HTTP/2 Proto3 gRPC APIs.
type Client struct {
	creds        Credentials
	apiBaseURL   string
	grpcTarget   string
	insecureGRPC bool
	pollInterval time.Duration
	maxPolls     int
	httpClient   *http.Client
	tokens       *TokenManager

	mu          sync.Mutex
	oauthScope  string
	groupID     string
	structureID string

	// writeMu serializes mutations per client so Terraform's parallel graph
	// does not trigger Foyer race conditions or HTTP 429 bursts.
	writeMu sync.Mutex
}

// NewClient initializes a new Foyer REST + gRPC client.
func NewClient(cfg ClientConfig) *Client {
	if cfg.APIBaseURL == "" {
		cfg.APIBaseURL = DefaultAPIBaseURL
	}
	if cfg.GRPCTarget == "" {
		cfg.GRPCTarget = DefaultGRPCTarget
	}
	if cfg.PollInterval == 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.MaxPolls == 0 {
		cfg.MaxPolls = 30
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		creds:        cfg.Credentials,
		apiBaseURL:   strings.TrimRight(cfg.APIBaseURL, "/"),
		grpcTarget:   cfg.GRPCTarget,
		insecureGRPC: cfg.InsecureGRPC,
		pollInterval: cfg.PollInterval,
		maxPolls:     cfg.MaxPolls,
		httpClient:   httpClient,
		tokens:       NewTokenManager(cfg.Credentials, cfg.AuthURL, httpClient),
		oauthScope:   DefaultOAuthScope,
		groupID:      strings.TrimSpace(cfg.Credentials.GroupID),
	}
}

// ResolveGroupID returns the configured group_id or auto-discovers it if exactly 1 group exists.
func (c *Client) ResolveGroupID(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.groupID != "" {
		gid := c.groupID
		c.mu.Unlock()
		return gid, nil
	}
	c.mu.Unlock()

	groups, err := c.GetGroups(ctx)
	if err != nil {
		return "", err
	}
	if len(groups) == 0 {
		return "", fmt.Errorf("no Google Wifi / Nest Wifi groups found for account %s", c.creds.Email)
	}
	if len(groups) > 1 {
		ids := make([]string, len(groups))
		for i, g := range groups {
			ids[i] = g.ID
		}
		return "", fmt.Errorf("multiple groups found (%s); specify `group_id` in the provider block or GWIFI_GROUP_ID", strings.Join(ids, ", "))
	}

	c.mu.Lock()
	c.groupID = groups[0].ID
	if groups[0].HgsStructureID != "" {
		c.structureID = groups[0].HgsStructureID
	}
	c.mu.Unlock()
	return groups[0].ID, nil
}

// ResolveStructureID resolves the Home Graph hgsStructureId for the active group.
func (c *Client) ResolveStructureID(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.structureID != "" {
		sid := c.structureID
		c.mu.Unlock()
		return sid, nil
	}
	c.mu.Unlock()

	g, err := c.GetGroup(ctx)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(g.HgsStructureID) == "" {
		return "", fmt.Errorf("group %s did not return an hgsStructureId", g.ID)
	}
	c.mu.Lock()
	c.structureID = g.HgsStructureID
	c.mu.Unlock()
	return g.HgsStructureID, nil
}

func (c *Client) getREST(ctx context.Context, relPath string, out any) error {
	return c.getRESTWithRetry(ctx, relPath, out, true)
}

func (c *Client) getRESTWithRetry(ctx context.Context, relPath string, out any, allowRetry bool) error {
	c.mu.Lock()
	scope := c.oauthScope
	c.mu.Unlock()

	tok, err := c.tokens.GetToken(ctx, scope, false)
	if err != nil {
		return err
	}

	endpoint := fmt.Sprintf("%s/%s?prettyPrint=false", c.apiBaseURL, strings.TrimLeft(relPath, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("foyer REST GET %s: %w", relPath, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized && allowRetry {
		if _, rerr := c.tokens.GetToken(ctx, scope, true); rerr != nil {
			return rerr
		}
		return c.getRESTWithRetry(ctx, relPath, out, false)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("reading foyer REST %s: %w", relPath, err)
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("foyer REST GET %s returned HTTP %d: %s", relPath, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if out != nil && len(body) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decoding foyer REST %s JSON: %w", relPath, err)
		}
	}
	return nil
}

// GetGroups fetches GET /v2/groups.
func (c *Client) GetGroups(ctx context.Context) ([]Group, error) {
	var resp GroupsResponse
	if err := c.getREST(ctx, "groups", &resp); err != nil {
		return nil, err
	}
	return resp.Groups, nil
}

// GetGroup fetches the active Group by resolved group_id.
func (c *Client) GetGroup(ctx context.Context) (*Group, error) {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return nil, err
	}
	groups, err := c.GetGroups(ctx)
	if err != nil {
		return nil, err
	}
	for i := range groups {
		if groups[i].ID == gid {
			if groups[i].HgsStructureID != "" {
				c.mu.Lock()
				c.structureID = groups[i].HgsStructureID
				c.mu.Unlock()
			}
			return &groups[i], nil
		}
	}
	return nil, fmt.Errorf("group %s not found", gid)
}

// GetStations fetches GET /v2/groups/{group_id}/stations.
func (c *Client) GetStations(ctx context.Context) ([]Station, error) {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return nil, err
	}
	var resp StationsResponse
	if err := c.getREST(ctx, fmt.Sprintf("groups/%s/stations", url.PathEscape(gid)), &resp); err != nil {
		return nil, err
	}
	return resp.Stations, nil
}

// WaitOperation polls GET /v2/operations/{id} until DONE or failure.
func (c *Client) WaitOperation(ctx context.Context, operationID string) error {
	if operationID == "" {
		return nil
	}
	for attempt := 0; attempt < c.maxPolls; attempt++ {
		var op OperationResponse
		if err := c.getREST(ctx, fmt.Sprintf("operations/%s", url.PathEscape(operationID)), &op); err != nil {
			return err
		}
		switch op.OperationState {
		case "DONE", "":
			return nil
		case "FAILED", "ERROR", "CANCELLED":
			return fmt.Errorf("foyer operation %s failed with state %s", operationID, op.OperationState)
		}
		if attempt < c.maxPolls-1 && c.pollInterval > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(c.pollInterval):
			}
		}
	}
	return fmt.Errorf("timed out waiting for foyer operation %s", operationID)
}

// GRPCUnary executes a raw Proto3 unary RPC against Foyer with automatic token refresh.
func (c *Client) GRPCUnary(ctx context.Context, method string, payload []byte, oauthScope string) ([]byte, error) {
	return c.grpcUnaryWithRetry(ctx, method, payload, oauthScope, true, false)
}

func (c *Client) grpcUnaryWithRetry(
	ctx context.Context,
	method string,
	payload []byte,
	oauthScope string,
	allowRetry bool,
	triedFallback bool,
) ([]byte, error) {
	scope := oauthScope
	if scope == "" {
		c.mu.Lock()
		scope = c.oauthScope
		c.mu.Unlock()
	}

	tok, err := c.tokens.GetToken(ctx, scope, false)
	if err != nil {
		return nil, err
	}

	var transportOpt grpc.DialOption
	if c.insecureGRPC {
		transportOpt = grpc.WithTransportCredentials(insecure.NewCredentials())
	} else {
		transportOpt = grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12}))
	}

	conn, err := grpc.NewClient(c.grpcTarget, transportOpt)
	if err != nil {
		return nil, fmt.Errorf("dialing foyer gRPC %s: %w", c.grpcTarget, err)
	}
	defer conn.Close()

	callCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+tok)
	var respBytes []byte
	var codec encoding.Codec = rawBytesCodec{}
	err = conn.Invoke(callCtx, method, &payload, &respBytes, grpc.ForceCodec(codec))
	if err != nil {
		st, _ := status.FromError(err)
		if st.Code() == codes.Unauthenticated {
			if allowRetry {
				if _, rerr := c.tokens.GetToken(ctx, scope, true); rerr != nil {
					return nil, rerr
				}
				return c.grpcUnaryWithRetry(ctx, method, payload, oauthScope, false, triedFallback)
			}
			if oauthScope == "" && !triedFallback && scope == DefaultOAuthScope {
				c.mu.Lock()
				c.oauthScope = FallbackOAuthScope
				c.mu.Unlock()
				if _, rerr := c.tokens.GetToken(ctx, FallbackOAuthScope, true); rerr != nil {
					return nil, rerr
				}
				return c.grpcUnaryWithRetry(ctx, method, payload, "", false, true)
			}
		}
		return nil, fmt.Errorf("foyer gRPC %s failed (%s): %s", method, st.Code(), st.Message())
	}
	return respBytes, nil
}

func (c *Client) writeOp(ctx context.Context, method string, payload []byte, wait bool) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	resp, err := c.GRPCUnary(ctx, method, payload, "")
	if err != nil {
		return err
	}
	if wait {
		if opID := ParseOperationID(resp); opID != "" {
			return c.WaitOperation(ctx, opID)
		}
	}
	return nil
}

// --- High-level typed resource operations ---

func (c *Client) SetDNS(ctx context.Context, mode string, ipv4, ipv6 []string) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	code, ok := DNSModeToCode(mode)
	if !ok {
		return fmt.Errorf("invalid DNS mode %q (expected auto, isp, or custom)", mode)
	}
	return c.writeOp(ctx, MethodUpdateDNS, EncodeUpdateDNSRequest(gid, code, ipv4, ipv6), true)
}

func (c *Client) SetStaticIP(ctx context.Context, stationID, ipAddress string, remove bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateStationStaticIP, EncodeUpdateStationStaticIPRequest(gid, stationID, ipAddress, remove), true)
}

func (c *Client) CreatePortForward(ctx context.Context, stationID, ipAddress string, wanStart, wanEnd, lanStart int, protocol string, ipv6 bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	tcp, udp, ok := ProtocolFlags(protocol)
	if !ok {
		return fmt.Errorf("invalid protocol %q", protocol)
	}
	if ipv6 {
		return c.writeOp(ctx, MethodCreateExposedPort, EncodeCreateExposedPortIPv6Request(gid, stationID, wanStart, wanEnd, tcp, udp), true)
	}
	return c.writeOp(ctx, MethodCreatePortForwarding, EncodeCreatePortForwardingRequest(gid, ipAddress, wanStart, wanEnd, lanStart, tcp, udp), true)
}

func (c *Client) DeletePortForward(ctx context.Context, stationID string, wanStart, wanEnd, lanStart int, protocol string, ipv6 bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	tcp, udp, ok := ProtocolFlags(protocol)
	if !ok {
		return fmt.Errorf("invalid protocol %q", protocol)
	}
	return c.writeOp(ctx, MethodDeleteExposedPort, EncodeDeleteExposedPortRequest(gid, stationID, wanStart, wanEnd, lanStart, tcp, udp, ipv6), true)
}

func (c *Client) SetIPv6(ctx context.Context, enabled bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateIPv6, EncodeBoolToggleRequest(gid, enabled), true)
}

func (c *Client) SetUPnP(ctx context.Context, enabled bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateUPnP, EncodeBoolToggleRequest(gid, enabled), true)
}

func (c *Client) SetWPA3(ctx context.Context, enabled bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateWPA3, EncodeBoolToggleRequest(gid, enabled), false)
}

func (c *Client) Set160MHz(ctx context.Context, enabled bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateSpectrumConfig, EncodeUpdateSpectrumConfigRequest(gid, enabled), false)
}

func (c *Client) SetBridgeMode(ctx context.Context, enabled bool) error {
	g, err := c.GetGroup(ctx)
	if err != nil {
		return err
	}
	apID := g.RootAPID()
	if apID == "" {
		return fmt.Errorf("cannot determine root access point ID for bridge mode")
	}
	return c.writeOp(ctx, MethodUpdateBridgeMode, EncodeBoolToggleRequest(apID, enabled), true)
}

func (c *Client) UpdateMeshNetwork(ctx context.Context) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateMeshNetwork, EncodeGroupIDRequest(gid), true)
}

func (c *Client) EnableLocalSpeedTest(ctx context.Context) error {
	g, err := c.GetGroup(ctx)
	if err != nil {
		return err
	}
	apID := g.RootAPID()
	if apID == "" {
		return fmt.Errorf("cannot determine root access point ID for local speed test")
	}
	return c.writeOp(ctx, MethodEnableLocalSpeedTest, EncodeGroupIDRequest(apID), true)
}

func (c *Client) SetLANAddresses(ctx context.Context, ip, netmask, dhcpBegin, dhcpEnd string) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateLANAddresses, EncodeUpdateLanAddressesRequest(gid, ip, netmask, dhcpBegin, dhcpEnd), true)
}

func (c *Client) SetGuestWiFi(ctx context.Context, enabled bool, ssid, psk string, sharedStationIDs []string) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateGuestWiFi, EncodeUpdateGuestWiFiRequest(gid, enabled, ssid, psk, sharedStationIDs), true)
}

func (c *Client) SetPrivacy(ctx context.Context, cloudServices, anonymousStats, nlosStats *bool) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateDataCollection, EncodeUpdateDataCollectionRequest(gid, cloudServices, anonymousStats, nlosStats), true)
}

func (c *Client) RenameStation(ctx context.Context, stationID, name string) error {
	gid, err := c.ResolveGroupID(ctx)
	if err != nil {
		return err
	}
	return c.writeOp(ctx, MethodUpdateStationName, EncodeUpdateStationNameRequest(gid, stationID, name), false)
}

// GetUserPreferences fetches all items for a Home Graph selector (e.g., 82=qos, 99=notifications).
func (c *Client) GetUserPreferences(ctx context.Context, selectorID int) ([]PreferenceItem, bool, error) {
	sid, err := c.ResolveStructureID(ctx)
	if err != nil {
		return nil, false, err
	}
	payload := EncodeGetUserPreferencesRequest(sid, selectorID)
	resp, err := c.GRPCUnary(ctx, MethodGetUserPreferences, payload, HomeGraphOAuthScope)
	if err != nil {
		if strings.Contains(strings.ToUpper(err.Error()), "INTERNAL") {
			return nil, false, nil
		}
		return nil, false, err
	}
	return ParseUserPreferencesResponse(resp), true, nil
}

// SetUserPreferences toggles one or more preference categories under a selector, preserving live bcli bytes.
func (c *Client) SetUserPreferences(ctx context.Context, selectorID int, desired map[int]bool) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	sid, err := c.ResolveStructureID(ctx)
	if err != nil {
		return err
	}
	current, supported, err := c.GetUserPreferences(ctx, selectorID)
	if err != nil {
		return err
	}
	if !supported {
		return fmt.Errorf("preference selector %d is not supported on this hardware", selectorID)
	}
	bcliByCat := make(map[int]string, len(current))
	for _, it := range current {
		bcliByCat[it.CategoryID] = it.BcliHex
	}

	updates := make([]PreferenceUpdate, 0, len(desired))
	for catID, enabled := range desired {
		updates = append(updates, PreferenceUpdate{
			CategoryID: catID,
			BcliHex:    bcliByCat[catID],
			Enabled:    enabled,
		})
	}
	payload, err := EncodeSetUserPreferencesRequest(sid, selectorID, updates)
	if err != nil {
		return err
	}
	resp, err := c.GRPCUnary(ctx, MethodSetUserPreferences, payload, HomeGraphOAuthScope)
	if err != nil {
		return err
	}
	_, errMsg := ParseSetUserPreferencesResponse(resp)
	if errMsg != "" {
		return fmt.Errorf("SetUserPreferences returned error: %s", errMsg)
	}
	return nil
}
