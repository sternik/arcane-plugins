package main

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestListProxyHostsCachesTokenAndRetries(t *testing.T) {
	var logins, hostsCalls, tokenCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tokens":
			logins.Add(1)
			var body struct {
				Identity string `json:"identity"`
				Secret   string `json:"secret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if body.Identity != "admin@example.com" || body.Secret != "secret" {
				http.Error(w, `{"error":{"message":"bad credentials"}}`, http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token":   "token-1",
				"expires": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
			})
		case "/api/nginx/proxy-hosts":
			hostsCalls.Add(1)
			if r.Header.Get("Authorization") == "Bearer expired" || r.Header.Get("Authorization") == "" {
				tokenCalls.Add(1)
				http.Error(w, `{"error":{"message":"unauthorized"}}`, http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"id":             5,
				"domain_names":   []string{"app.example.com"},
				"forward_scheme": "http",
				"forward_host":   "192.0.2.10",
				"forward_port":   8080,
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := settings{
		URL:      server.URL + "/api",
		Identity: "admin@example.com",
		Secret:   "secret",
	}
	hosts, err := listProxyHosts(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 1 || hosts[0].ID != 5 || hosts[0].ForwardPort != 8080 {
		t.Fatalf("hosts = %+v", hosts)
	}
	if _, err = listProxyHosts(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 1 {
		t.Errorf("logins = %d, want 1 (token should be cached)", logins.Load())
	}

	// Force the cache to contain an expired token and check that a 401 triggers a new login.
	tokens.mu.Lock()
	tokens.key = settingsKey(cfg)
	tokens.token = "expired"
	tokens.expires = time.Now().Add(time.Hour)
	tokens.mu.Unlock()
	if _, err = listProxyHosts(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	if logins.Load() != 2 || tokenCalls.Load() != 1 || hostsCalls.Load() != 4 {
		t.Errorf("logins=%d tokenCalls=%d hostsCalls=%d", logins.Load(), tokenCalls.Load(), hostsCalls.Load())
	}

	bad := settings{URL: server.URL + "/api", Identity: "admin@example.com", Secret: "wrong"}
	if _, err = listProxyHosts(context.Background(), bad); err == nil {
		t.Error("expected login error")
	} else if !strings.Contains(err.Error(), "invalid email or password") {
		t.Errorf("login error = %q", err)
	}
}

func TestCredentialsChanged(t *testing.T) {
	base := map[string]any{"url": "https://npm/api", "identity": "a", "secret": "s"}
	if credentialsChanged(base, maps.Clone(base)) {
		t.Error("unchanged credentials reported as changed")
	}
	changed := maps.Clone(base)
	changed["secret"] = "other"
	if !credentialsChanged(base, changed) {
		t.Error("changed secret not detected")
	}
}

// TestLiveProxyManager is skipped unless npm_api_url, npm_login and npm_password are set.
func TestLiveProxyManager(t *testing.T) {
	url := os.Getenv("npm_api_url")
	if url == "" {
		t.Skip("npm_api_url not set")
	}
	cfg, err := parseSettings(map[string]any{
		"url":         url,
		"identity":    os.Getenv("npm_login"),
		"secret":      os.Getenv("npm_password"),
		"zone":        "example.com",
		"mode":        "host",
		"hostAddress": "192.0.2.10",
	})
	if err != nil {
		t.Fatal(err)
	}
	hosts, err := listProxyHosts(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) == 0 {
		t.Error("expected at least one proxy host")
	}
	t.Logf("Proxy Manager API OK, %d proxy hosts", len(hosts))
}
