package main

import (
	"strings"
	"testing"
)

func TestInferHostDefaults(t *testing.T) {
	hosts := []proxyHost{
		{ID: 1, CertificateID: 5, SSLForced: true, AllowWebsocketUpgrade: true, Enabled: true},
		{ID: 2, CertificateID: 5, SSLForced: true, AllowWebsocketUpgrade: false, Enabled: true},
		{ID: 3, CertificateID: 7, SSLForced: false, AllowWebsocketUpgrade: true, Enabled: true},
	}
	defaults := inferHostDefaults(hosts)
	if defaults.CertificateID != 5 {
		t.Errorf("certificate = %d, want 5", defaults.CertificateID)
	}
	if !defaults.SSLForced || !defaults.AllowWebsocketUpgrade {
		t.Errorf("defaults = %+v", defaults)
	}
	if empty := inferHostDefaults(nil); empty.CertificateID != 0 || !empty.AllowWebsocketUpgrade {
		t.Errorf("empty defaults = %+v", empty)
	}
}

func TestHostMatchesExact(t *testing.T) {
	host := proxyHost{
		DomainNames:   []string{"app.example.com", "photos.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   8080,
	}
	if !hostMatchesExact(host, []string{"PHOTOS.example.com", "app.example.com"}, "http", "192.0.2.10", 8080) {
		t.Error("expected exact match with different order and case")
	}
	if hostMatchesExact(host, []string{"app.example.com"}, "http", "192.0.2.10", 8080) {
		t.Error("removed alias should not match exactly")
	}
	if hostMatchesExact(host, []string{"app.example.com", "photos.example.com"}, "https", "192.0.2.10", 8080) {
		t.Error("scheme change should not match exactly")
	}
}

func TestDomainConflict(t *testing.T) {
	hosts := []proxyHost{
		{ID: 3, DomainNames: []string{"device.example.com"}, ForwardScheme: "https", ForwardHost: "192.0.2.1", ForwardPort: 443},
	}
	item := &row{Container: "device", Domain: "device.example.com", State: statePending}
	if conflict := domainConflict([]string{"device.example.com"}, item, hosts); !strings.Contains(conflict, "192.0.2.1:443") {
		t.Errorf("conflict = %q", conflict)
	}
	item.State = stateExists
	item.NpmHostID = 3
	if conflict := domainConflict([]string{"device.example.com"}, item, hosts); conflict != "" {
		t.Errorf("own host should not conflict: %q", conflict)
	}
}

func TestHostBelongsToRow(t *testing.T) {
	host := proxyHost{DomainNames: []string{"app.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 2283}
	item := row{Container: "app_server", Domain: "app-server.example.com", Scheme: "http", TargetHost: "192.0.2.10", TargetPort: 2283, State: stateExists}
	if !hostBelongsToRow(host, item) {
		t.Error("target match should belong to row")
	}
	host.ForwardPort = 9999
	host.DomainNames = []string{"other.example.com"}
	if hostBelongsToRow(host, item) {
		t.Error("unrelated host should not belong to row")
	}
}

func TestCreateAndUpdateBodies(t *testing.T) {
	defaults := hostDefaults{CertificateID: 5, SSLForced: true, AllowWebsocketUpgrade: true}
	created := createHostBody(defaults, []string{"app.example.com"}, "http", "192.0.2.10", 8080)
	if created["certificate_id"] != 5 || created["ssl_forced"] != true || created["enabled"] != true {
		t.Errorf("created body = %v", created)
	}
	host := proxyHost{
		ID: 7, DomainNames: []string{"app.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8080,
		CertificateID: 5, SSLForced: true, Enabled: true, AdvancedConfig: "# custom",
		Meta: map[string]any{"nginx_online": true}, Locations: []any{map[string]any{"path": "/api"}},
	}
	updated := updateHostBody(host, []string{"app.example.com", "photos.example.com"}, "https", "192.0.2.10", 8443)
	if updated["certificate_id"] != 5 || updated["ssl_forced"] != true || updated["advanced_config"] != "# custom" {
		t.Errorf("update did not preserve settings: %v", updated)
	}
	if updated["forward_scheme"] != "https" || updated["forward_port"] != 8443 {
		t.Errorf("update target = %v:%v", updated["forward_scheme"], updated["forward_port"])
	}
}
