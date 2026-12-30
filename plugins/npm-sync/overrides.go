package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"getarcane.dev/types/v3/plugin"
)

// setOverride stores or removes a manual edit for one container without
// changing the proxy host. Saving edits uses applyOverride instead.
func setOverride(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	container, _ := ctx.Params["container"].(string)
	container = strings.TrimSpace(container)
	if container == "" {
		return errors.New(tr("container is required", "pole container jest wymagane"))
	}
	reset, _ := ctx.Params["reset"].(bool)

	overridesMu.Lock()
	overrides, err := loadOverrides(ctx)
	if err != nil {
		overridesMu.Unlock()
		return err
	}
	if reset {
		delete(overrides, container)
	} else {
		raw, rawErr := rawSettings(ctx)
		if rawErr != nil {
			overridesMu.Unlock()
			return rawErr
		}
		cfg, parseErr := parseSettings(raw)
		if parseErr != nil {
			overridesMu.Unlock()
			return parseErr
		}
		next, buildErr := buildOverride(ctx.Params, cfg.Zone)
		if buildErr != nil {
			overridesMu.Unlock()
			return buildErr
		}
		if isEmptyOverride(next) {
			delete(overrides, container)
		} else {
			overrides[container] = next
		}
	}
	if saveErr := saveOverrides(ctx, overrides); saveErr != nil {
		overridesMu.Unlock()
		return saveErr
	}
	overridesMu.Unlock()
	return requestSync(ctx)
}

func isEmptyOverride(item override) bool {
	return item.Host == "" && len(item.Aliases) == 0 && item.Scheme == "" && item.Port == 0 && !item.Disabled
}

func buildOverride(params map[string]any, zone string) (override, error) {
	var result override
	if host, _ := params["host"].(string); strings.TrimSpace(host) != "" {
		host = strings.TrimSpace(host)
		if _, err := parseDomainInput(host, zone); err != nil {
			return override{}, err
		}
		result.Host = host
	}
	for _, alias := range aliasesFromParams(params["aliases"]) {
		alias = strings.TrimSpace(alias)
		if alias == "" {
			continue
		}
		if _, err := parseDomainInput(alias, zone); err != nil {
			return override{}, err
		}
		if !slices.Contains(result.Aliases, alias) {
			result.Aliases = append(result.Aliases, alias)
		}
	}
	if scheme, _ := params["scheme"].(string); strings.TrimSpace(scheme) != "" {
		scheme = strings.ToLower(strings.TrimSpace(scheme))
		if scheme != "http" && scheme != "https" {
			return override{}, fmt.Errorf(tr("invalid scheme %q", "nieprawidłowy schemat %q"), scheme)
		}
		result.Scheme = scheme
	}
	if value, ok := params["port"]; ok {
		port, err := parsePortParam(value)
		if err != nil {
			return override{}, err
		}
		result.Port = port
	}
	result.Disabled, _ = params["disabled"].(bool)
	return result, nil
}

func aliasesFromParams(value any) []string {
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	case string:
		return strings.FieldsFunc(typed, func(char rune) bool {
			return char == ',' || char == ';' || char == '\n' || char == '\r' || char == ' ' || char == '\t'
		})
	default:
		return nil
	}
}

func parsePortParam(value any) (int, error) {
	var port int
	switch typed := value.(type) {
	case nil:
		return 0, nil
	case string:
		typed = strings.TrimSpace(typed)
		if typed == "" {
			return 0, nil
		}
		parsed, err := strconv.Atoi(typed)
		if err != nil {
			return 0, fmt.Errorf(tr("invalid port %q", "nieprawidłowy port %q"), typed)
		}
		port = parsed
	case float64:
		if typed != float64(int(typed)) {
			return 0, fmt.Errorf(tr("invalid port %v", "nieprawidłowy port %v"), typed)
		}
		port = int(typed)
	case int:
		port = typed
	case int64:
		port = int(typed)
	default:
		return 0, fmt.Errorf(tr("invalid port %v", "nieprawidłowy port %v"), typed)
	}
	if port != 0 && (port < 1 || port > 65535) {
		return 0, fmt.Errorf(tr("invalid port %d", "nieprawidłowy port %d"), port)
	}
	return port, nil
}

func loadOverrides(ctx plugin.Context) (map[string]override, error) {
	result := make(map[string]override)
	value, err := ctx.Call(plugin.Request{
		Operation: "storage.get",
		Path:      map[string]string{"key": "overrides"},
	})
	if err != nil {
		return nil, err
	}
	if value == nil {
		return result, nil
	}
	raw, ok := value.(map[string]any)
	if !ok {
		return result, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf(tr("read overrides: %w", "odczyt nadpisań: %w"), err)
	}
	return result, nil
}

func saveOverrides(ctx plugin.Context, overrides map[string]override) error {
	if len(overrides) == 0 {
		_, err := ctx.Call(plugin.Request{
			Operation: "storage.delete",
			Path:      map[string]string{"key": "overrides"},
		})
		return err
	}
	_, err := ctx.Call(plugin.Request{
		Operation: "storage.set",
		Path:      map[string]string{"key": "overrides"},
		Body:      overrides,
	})
	return err
}
