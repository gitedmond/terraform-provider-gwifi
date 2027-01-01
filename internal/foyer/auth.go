// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package foyer

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const tokenRefreshMargin = 5 * time.Minute

// Credentials holds the Google Play Services master token parameters shared with gwifi.
type Credentials struct {
	Email       string `json:"email"`
	MasterToken string `json:"master_token"`
	AndroidID   string `json:"android_id"`
	GroupID     string `json:"group_id"`
}

// DefaultConfigPath returns ~/.config/gwifi/config.json (shared with the gwifi CLI).
func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "gwifi", "config.json")
}

// ExpandPath expands a leading ~/ to the user's home directory.
func ExpandPath(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, p[2:])
		}
	}
	return p
}

// LoadCredentials resolves credentials with precedence: explicit > env vars > config file.
func LoadCredentials(explicit Credentials, configPath string) (Credentials, error) {
	resolved := Credentials{}

	// 1. Lowest precedence: shared gwifi config.json (skipped if explicit full credentials were supplied without config_path)
	hasExplicitFull := strings.TrimSpace(explicit.Email) != "" &&
		strings.TrimSpace(explicit.MasterToken) != "" &&
		strings.TrimSpace(explicit.AndroidID) != ""
	cfgPath := configPath
	if cfgPath == "" {
		cfgPath = os.Getenv("GWIFI_CONFIG_PATH")
	}
	if cfgPath == "" && !hasExplicitFull {
		cfgPath = DefaultConfigPath()
	}
	cfgPath = ExpandPath(cfgPath)
	if cfgPath != "" {
		if raw, err := os.ReadFile(cfgPath); err == nil {
			var fileCfg Credentials
			if jerr := json.Unmarshal(raw, &fileCfg); jerr != nil {
				return Credentials{}, fmt.Errorf("invalid gwifi config JSON at %s: %w", cfgPath, jerr)
			}
			resolved = fileCfg
		} else if !errors.Is(err, os.ErrNotExist) && configPath != "" {
			return Credentials{}, fmt.Errorf("failed reading gwifi config at %s: %w", cfgPath, err)
		}
	}

	// 2. Environment variables
	if v := strings.TrimSpace(os.Getenv("GWIFI_EMAIL")); v != "" {
		resolved.Email = v
	}
	if v := strings.TrimSpace(os.Getenv("GWIFI_MASTER_TOKEN")); v != "" {
		resolved.MasterToken = v
	}
	if v := strings.TrimSpace(os.Getenv("GWIFI_ANDROID_ID")); v != "" {
		resolved.AndroidID = v
	}
	if v := strings.TrimSpace(os.Getenv("GWIFI_GROUP_ID")); v != "" {
		resolved.GroupID = v
	}

	// 3. Explicit provider attributes
	if v := strings.TrimSpace(explicit.Email); v != "" {
		resolved.Email = v
	}
	if v := strings.TrimSpace(explicit.MasterToken); v != "" {
		resolved.MasterToken = v
	}
	if v := strings.TrimSpace(explicit.AndroidID); v != "" {
		resolved.AndroidID = v
	}
	if v := strings.TrimSpace(explicit.GroupID); v != "" {
		resolved.GroupID = v
	}

	if resolved.Email == "" || resolved.MasterToken == "" || resolved.AndroidID == "" {
		return Credentials{}, fmt.Errorf(
			"incomplete gwifi credentials: run `gwifi auth` to populate %s or set GWIFI_EMAIL, GWIFI_MASTER_TOKEN, and GWIFI_ANDROID_ID",
			DefaultConfigPath(),
		)
	}
	return resolved, nil
}

type cachedToken struct {
	token  string
	expiry time.Time
}

// TokenManager mints and caches per-scope Google Play Services OAuth2 Bearer tokens.
type TokenManager struct {
	creds      Credentials
	authURL    string
	httpClient *http.Client
	nowFunc    func() time.Time

	mu    sync.Mutex
	cache map[string]cachedToken
}

// NewTokenManager creates a thread-safe OAuth2 token minter.
func NewTokenManager(creds Credentials, authURL string, httpClient *http.Client) *TokenManager {
	if authURL == "" {
		authURL = DefaultAuthURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &TokenManager{
		creds:      creds,
		authURL:    authURL,
		httpClient: httpClient,
		nowFunc:    time.Now,
		cache:      make(map[string]cachedToken),
	}
}

// GetToken returns a cached access token or mints a fresh one for the given OAuth service scope.
func (tm *TokenManager) GetToken(ctx context.Context, service string, forceRefresh bool) (string, error) {
	if service == "" {
		service = DefaultOAuthScope
	}
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if !forceRefresh {
		if entry, ok := tm.cache[service]; ok && entry.expiry.Sub(tm.nowFunc()) > tokenRefreshMargin {
			return entry.token, nil
		}
	}

	tok, exp, err := tm.mintLocked(ctx, service)
	if err != nil {
		return "", err
	}
	tm.cache[service] = cachedToken{token: tok, expiry: exp}
	return tok, nil
}

func (tm *TokenManager) mintLocked(ctx context.Context, service string) (string, time.Time, error) {
	form := url.Values{}
	form.Set("accountType", "HOSTED_OR_GOOGLE")
	form.Set("Email", tm.creds.Email)
	form.Set("has_permission", "1")
	form.Set("EncryptedPasswd", tm.creds.MasterToken)
	form.Set("service", service)
	form.Set("source", "android")
	form.Set("androidId", tm.creds.AndroidID)
	form.Set("app", GoogleHomeAppPackage)
	form.Set("client_sig", GoogleHomeClientSig)
	form.Set("device_country", "us")
	form.Set("operatorCountry", "us")
	form.Set("lang", "en")
	form.Set("sdk_version", "17")
	form.Set("google_play_services_version", "240913000")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tm.authURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "GoogleAuth/1.4")
	req.Header.Set("Accept-Encoding", "identity")

	resp, err := tm.httpClient.Do(req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("google auth request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("reading google auth response: %w", err)
	}

	kv := parseAuthKeyValues(string(body))
	if tok := kv["Auth"]; tok != "" {
		exp := tm.nowFunc().Add(55 * time.Minute)
		if rawExp := kv["Expiry"]; rawExp != "" {
			if unixSec, perr := strconv.ParseInt(rawExp, 10, 64); perr == nil && unixSec > 0 {
				exp = time.Unix(unixSec, 0)
			}
		}
		return tok, exp, nil
	}

	errReason := kv["Error"]
	if errReason == "" {
		errReason = fmt.Sprintf("HTTP %d (no Auth token in response)", resp.StatusCode)
	}
	return "", time.Time{}, fmt.Errorf("google oauth mint failed for %s: %s", service, errReason)
}

func parseAuthKeyValues(text string) map[string]string {
	out := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if idx := strings.IndexByte(line, '='); idx > 0 {
			out[line[:idx]] = line[idx+1:]
		}
	}
	return out
}
