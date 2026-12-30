package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"

	"getarcane.dev/types/v3/plugin"
)

func rawSettings(ctx plugin.Context) (map[string]any, error) {
	value, err := ctx.Call(plugin.Request{
		Operation: "storage.get",
		Path:      map[string]string{"key": "settings"},
	})
	if err != nil {
		return nil, err
	}
	raw := mapsCollect(ctx.Config)
	if saved, ok := value.(map[string]any); ok {
		for key, item := range saved {
			raw[key] = item
		}
	}
	return raw, nil
}

func mapsCollect(source map[string]any) map[string]any {
	result := make(map[string]any, len(source))
	for key, item := range source {
		result[key] = item
	}
	return result
}

func viewSettings(raw map[string]any) settingsView {
	text := func(key string) string {
		value, _ := raw[key].(string)
		return strings.TrimSpace(value)
	}
	secret, _ := raw["secret"].(string)
	return settingsView{
		URL:         text("url"),
		Identity:    text("identity"),
		Zone:        text("zone"),
		Mode:        stringOr(text("mode"), "host"),
		HostAddress: text("hostAddress"),
		Network:     text("network"),
		Scheme:      stringOr(strings.ToLower(text("scheme")), "http"),
		HasSecret:   strings.TrimSpace(secret) != "",
	}
}

func stringOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func parseSettings(raw map[string]any) (settings, error) {
	data, err := json.Marshal(raw)
	if err != nil {
		return settings{}, err
	}
	var cfg settings
	if parseErr := json.Unmarshal(data, &cfg, json.RejectUnknownMembers(true)); parseErr != nil {
		if bad, ok := errors.AsType[*json.SemanticError](parseErr); ok {
			return settings{}, fmt.Errorf(tr("invalid setting %s", "nieprawidłowe ustawienie %s"), strings.Trim(string(bad.JSONPointer), "/"))
		}
		return settings{}, parseErr
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.Identity = strings.TrimSpace(cfg.Identity)
	cfg.Zone = strings.ToLower(strings.Trim(strings.TrimSpace(cfg.Zone), "."))
	cfg.Mode = strings.ToLower(stringOr(strings.TrimSpace(cfg.Mode), "host"))
	cfg.HostAddress = strings.TrimSpace(cfg.HostAddress)
	cfg.Network = strings.TrimSpace(cfg.Network)
	cfg.Scheme = strings.ToLower(stringOr(strings.TrimSpace(cfg.Scheme), "http"))

	switch {
	case cfg.URL == "":
		return settings{}, errors.New(tr("set the Nginx Proxy Manager API URL", "ustaw adres URL API Proxy Managera"))
	case cfg.Identity == "":
		return settings{}, errors.New(tr("set the Nginx Proxy Manager email", "ustaw e-mail Proxy Managera"))
	case strings.TrimSpace(cfg.Secret) == "":
		return settings{}, errors.New(tr("set the Nginx Proxy Manager password", "ustaw hasło Proxy Managera"))
	case cfg.Zone == "":
		return settings{}, errors.New(tr("set the base domain", "ustaw domenę bazową"))
	}
	normalized, err := normalizeURL(cfg.URL)
	if err != nil {
		return settings{}, err
	}
	cfg.URL = normalized
	if !validDomain.MatchString(cfg.Zone) {
		return settings{}, fmt.Errorf(tr("invalid base domain %q", "nieprawidłowa domena bazowa %q"), cfg.Zone)
	}
	if cfg.Mode != "host" && cfg.Mode != "container" {
		return settings{}, fmt.Errorf(tr("invalid mode %q", "nieprawidłowy tryb %q"), cfg.Mode)
	}
	if cfg.Scheme != "http" && cfg.Scheme != "https" {
		return settings{}, fmt.Errorf(tr("invalid scheme %q", "nieprawidłowy schemat %q"), cfg.Scheme)
	}
	if cfg.Mode == "host" && cfg.HostAddress != "" && !validHost.MatchString(cfg.HostAddress) {
		return settings{}, fmt.Errorf(tr("invalid host address %q", "nieprawidłowy adres hosta %q"), cfg.HostAddress)
	}
	return cfg, nil
}

func normalizeURL(raw string) (string, error) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf(tr("invalid Nginx Proxy Manager API URL %q", "nieprawidłowy adres URL API Proxy Managera %q"), raw)
	}
	if !strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/api") {
		raw += "/api"
	}
	return raw, nil
}

func credentialsChanged(previous, current map[string]any) bool {
	for _, key := range []string{"url", "identity", "secret"} {
		before, _ := previous[key].(string)
		after, _ := current[key].(string)
		if strings.TrimSpace(before) != strings.TrimSpace(after) {
			return true
		}
	}
	return false
}

// inferHostAddress picks the most common forward host from the existing proxy
// hosts, so the host address setting can stay empty on a single Docker host.
func inferHostAddress(hosts []proxyHost) string {
	counts := make(map[string]int)
	for _, host := range hosts {
		value := strings.TrimSuffix(strings.TrimSpace(host.ForwardHost), ".")
		if value == "" || strings.EqualFold(value, "localhost") || strings.EqualFold(value, "host.docker.internal") {
			continue
		}
		if addr, err := netip.ParseAddr(value); err == nil && (addr.IsLoopback() || addr.IsUnspecified()) {
			continue
		}
		counts[value]++
	}
	best, bestCount := "", 0
	for value, count := range counts {
		if count > bestCount || (count == bestCount && (best == "" || value < best)) {
			best, bestCount = value, count
		}
	}
	return best
}
