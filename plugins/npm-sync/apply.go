package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"getarcane.dev/types/v3/plugin"
)

// applyOverride saves the manual override for one container and creates or updates
// its proxy host in Nginx Proxy Manager. If applying fails the override is restored.
func applyOverride(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	container, _ := ctx.Params["container"].(string)
	container = strings.TrimSpace(container)
	if container == "" {
		return errors.New(tr("container is required", "pole container jest wymagane"))
	}
	raw, err := rawSettings(ctx)
	if err != nil {
		return err
	}
	cfg, err := parseSettings(raw)
	if err != nil {
		return err
	}
	next, err := buildOverride(ctx.Params, cfg.Zone)
	if err != nil {
		return err
	}

	overridesMu.Lock()
	overrides, err := loadOverrides(ctx)
	if err != nil {
		overridesMu.Unlock()
		return err
	}
	previous, hadPrevious := overrides[container]
	if next.Host == "" && len(next.Aliases) == 0 && next.Scheme == "" && next.Port == 0 && !next.Disabled {
		delete(overrides, container)
	} else {
		overrides[container] = next
	}
	if err = saveOverrides(ctx, overrides); err != nil {
		overridesMu.Unlock()
		return err
	}
	overridesMu.Unlock()

	rollback := func() {
		overridesMu.Lock()
		if current, loadErr := loadOverrides(ctx); loadErr == nil {
			if hadPrevious {
				current[container] = previous
			} else {
				delete(current, container)
			}
			_ = saveOverrides(ctx, current)
		}
		overridesMu.Unlock()
		_ = requestSync(ctx)
	}

	if err = requestSync(ctx); err != nil {
		rollback()
		return err
	}
	current := last.Load()
	if current == nil {
		rollback()
		return errors.New(tr("run sync first", "najpierw wykonaj synchronizację"))
	}
	var item *row
	for index := range current.Containers {
		if current.Containers[index].Container == container {
			item = &current.Containers[index]
			break
		}
	}
	if item == nil {
		rollback()
		return fmt.Errorf(tr("container %q is not among the running containers", "kontener %q nie jest wśród działających kontenerów"), container)
	}
	if item.State == stateDisabled {
		ctx.Result["action"] = "skipped"
		ctx.Result["container"] = container
		return nil
	}

	switch item.State {
	case stateExternal, stateDuplicate, stateInvalid, stateNoIP, stateNoPort, stateAmbiguousPort, stateNotPublished, stateSecondary:
		rollback()
		detail := item.Detail
		if detail == "" {
			detail = item.State
		}
		return errors.New(tr("cannot save in the Proxy Manager: ", "nie można zapisać w Proxy Managerze: ") + detail)
	}
	if item.TargetHost == "" || item.TargetPort == 0 {
		rollback()
		return errors.New(tr("the proxy host has no forward target", "host proxy nie ma celu przekierowania"))
	}

	domains := append([]string{item.Domain}, item.Aliases...)
	liveHosts, err := listProxyHosts(ctx, cfg)
	if err != nil {
		rollback()
		return err
	}
	if conflict := domainConflict(domains, item, liveHosts); conflict != "" {
		rollback()
		return errors.New(tr("domain conflict: ", "konflikt domeny: ") + conflict)
	}

	action := ""
	hostID := 0
	switch item.State {
	case statePending:
		defaults := inferHostDefaults(liveHosts)
		created, createErr := createProxyHost(ctx, cfg, createHostBody(defaults, domains, item.Scheme, item.TargetHost, item.TargetPort))
		if createErr != nil {
			rollback()
			return createErr
		}
		action = "created"
		hostID = created.ID
	case stateExists, stateDiffers:
		var existing *proxyHost
		for index := range liveHosts {
			if liveHosts[index].ID == item.NpmHostID {
				existing = &liveHosts[index]
				break
			}
		}
		if existing == nil {
			rollback()
			return errors.New(tr("the proxy host disappeared; run sync and try again", "host proxy zniknął; wykonaj synchronizację i spróbuj ponownie"))
		}
		hostID = existing.ID
		if hostMatchesExact(*existing, domains, item.Scheme, item.TargetHost, item.TargetPort) {
			action = "unchanged"
		} else {
			if updateErr := updateProxyHost(ctx, cfg, existing.ID, updateHostBody(*existing, domains, item.Scheme, item.TargetHost, item.TargetPort)); updateErr != nil {
				rollback()
				return updateErr
			}
			action = "updated"
		}
	default:
		rollback()
		return fmt.Errorf(tr("cannot apply state %q", "nie można zastosować stanu %q"), item.State)
	}

	_ = requestSync(ctx)
	if hostID == 0 {
		if refreshed := last.Load(); refreshed != nil {
			for index := range refreshed.Containers {
				if refreshed.Containers[index].Container == container {
					hostID = refreshed.Containers[index].NpmHostID
					break
				}
			}
		}
	}
	ctx.Result["action"] = action
	ctx.Result["hostId"] = hostID
	ctx.Result["container"] = container
	return nil
}

func domainConflict(domains []string, item *row, hosts []proxyHost) string {
	desired := make(map[string]bool, len(domains))
	for _, domain := range domains {
		desired[normalizeDomain(domain)] = true
	}
	ownID := 0
	if item.State == stateExists || item.State == stateDiffers {
		ownID = item.NpmHostID
	}
	for _, host := range hosts {
		if ownID != 0 && host.ID == ownID {
			continue
		}
		for _, domain := range host.DomainNames {
			if desired[normalizeDomain(domain)] {
				return fmt.Sprintf("%s (%s)", domain, formatTarget(host.ForwardScheme, host.ForwardHost, host.ForwardPort))
			}
		}
	}
	return ""
}

func hostMatchesExact(host proxyHost, domains []string, scheme, targetHost string, targetPort int) bool {
	if !forwardMatches(host, scheme, targetHost, targetPort) {
		return false
	}
	existing := make([]string, 0, len(host.DomainNames))
	for _, domain := range host.DomainNames {
		existing = append(existing, normalizeDomain(domain))
	}
	wanted := make([]string, 0, len(domains))
	for _, domain := range domains {
		wanted = append(wanted, normalizeDomain(domain))
	}
	slices.Sort(existing)
	slices.Sort(wanted)
	return slices.Equal(existing, wanted)
}

func createHostBody(defaults hostDefaults, domains []string, scheme, targetHost string, targetPort int) map[string]any {
	return map[string]any{
		"domain_names":            domains,
		"forward_scheme":          scheme,
		"forward_host":            targetHost,
		"forward_port":            targetPort,
		"access_list_id":          defaults.AccessListID,
		"certificate_id":          defaults.CertificateID,
		"ssl_forced":              defaults.SSLForced,
		"caching_enabled":         defaults.CachingEnabled,
		"block_exploits":          defaults.BlockExploits,
		"advanced_config":         "",
		"meta":                    map[string]any{"letsencrypt_agree": false, "dns_challenge": false},
		"allow_websocket_upgrade": defaults.AllowWebsocketUpgrade,
		"http2_support":           defaults.HTTP2Support,
		"enabled":                 true,
		"locations":               []any{},
		"hsts_enabled":            defaults.HSTSEnabled,
		"hsts_subdomains":         defaults.HSTSSubdomains,
		"trust_forwarded_proto":   defaults.TrustForwardedProto,
	}
}

func updateHostBody(host proxyHost, domains []string, scheme, targetHost string, targetPort int) map[string]any {
	meta := host.Meta
	if meta == nil {
		meta = map[string]any{}
	}
	locations := host.Locations
	if locations == nil {
		locations = []any{}
	}
	return map[string]any{
		"domain_names":            domains,
		"forward_scheme":          scheme,
		"forward_host":            targetHost,
		"forward_port":            targetPort,
		"access_list_id":          host.AccessListID,
		"certificate_id":          host.CertificateID,
		"ssl_forced":              host.SSLForced,
		"caching_enabled":         host.CachingEnabled,
		"block_exploits":          host.BlockExploits,
		"advanced_config":         host.AdvancedConfig,
		"meta":                    meta,
		"allow_websocket_upgrade": host.AllowWebsocketUpgrade,
		"http2_support":           host.HTTP2Support,
		"enabled":                 host.Enabled,
		"locations":               locations,
		"hsts_enabled":            host.HSTSEnabled,
		"hsts_subdomains":         host.HSTSSubdomains,
		"trust_forwarded_proto":   host.TrustForwardedProto,
	}
}

func inferHostDefaults(hosts []proxyHost) hostDefaults {
	defaults := hostDefaults{AllowWebsocketUpgrade: true}
	if len(hosts) == 0 {
		return defaults
	}
	majority := func(get func(proxyHost) bool, tie bool) bool {
		yes, no := 0, 0
		for _, host := range hosts {
			if get(host) {
				yes++
			} else {
				no++
			}
		}
		if yes == no {
			return tie
		}
		return yes > no
	}
	defaults.SSLForced = majority(func(host proxyHost) bool { return host.SSLForced }, false)
	defaults.CachingEnabled = majority(func(host proxyHost) bool { return host.CachingEnabled }, false)
	defaults.BlockExploits = majority(func(host proxyHost) bool { return host.BlockExploits }, false)
	defaults.AllowWebsocketUpgrade = majority(func(host proxyHost) bool { return host.AllowWebsocketUpgrade }, true)
	defaults.HTTP2Support = majority(func(host proxyHost) bool { return host.HTTP2Support }, false)
	defaults.HSTSEnabled = majority(func(host proxyHost) bool { return host.HSTSEnabled }, false)
	defaults.HSTSSubdomains = majority(func(host proxyHost) bool { return host.HSTSSubdomains }, false)
	defaults.TrustForwardedProto = majority(func(host proxyHost) bool { return host.TrustForwardedProto }, false)

	certCounts := make(map[int]int)
	for _, host := range hosts {
		if host.CertificateID > 0 {
			certCounts[host.CertificateID]++
		}
	}
	defaults.CertificateID = mostCommonID(certCounts, 0)

	accessCounts := make(map[int]int)
	for _, host := range hosts {
		accessCounts[host.AccessListID]++
	}
	defaults.AccessListID = mostCommonID(accessCounts, 0)
	return defaults
}

func mostCommonID(counts map[int]int, fallback int) int {
	best, bestCount := fallback, 0
	for id, count := range counts {
		if count > bestCount || (count == bestCount && id < best) {
			best, bestCount = id, count
		}
	}
	return best
}

// deleteOverride deletes the proxy host in Nginx Proxy Manager that belongs to this
// container. The saved override stays, so the row becomes "would create" again.
func deleteContainerHost(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	container, _ := ctx.Params["container"].(string)
	container = strings.TrimSpace(container)
	if container == "" {
		return errors.New(tr("container is required", "pole container jest wymagane"))
	}
	raw, err := rawSettings(ctx)
	if err != nil {
		return err
	}
	cfg, err := parseSettings(raw)
	if err != nil {
		return err
	}
	current := last.Load()
	if current == nil {
		if err = requestSync(ctx); err != nil {
			return err
		}
		current = last.Load()
	}
	if current == nil {
		return errors.New(tr("run sync first", "najpierw wykonaj synchronizację"))
	}
	var item *row
	for index := range current.Containers {
		if current.Containers[index].Container == container {
			item = &current.Containers[index]
			break
		}
	}
	if item == nil {
		return fmt.Errorf(tr("container %q is not among the running containers", "kontener %q nie jest wśród działających kontenerów"), container)
	}
	if item.NpmHostID == 0 || (item.State != stateExists && item.State != stateDiffers) {
		return errors.New(tr("this container has no proxy host in the Proxy Manager to delete", "ten kontener nie ma hosta proxy w Proxy Managerze do usunięcia"))
	}
	liveHosts, err := listProxyHosts(ctx, cfg)
	if err != nil {
		return err
	}
	var existing *proxyHost
	for index := range liveHosts {
		if liveHosts[index].ID == item.NpmHostID {
			existing = &liveHosts[index]
			break
		}
	}
	if existing == nil {
		_ = requestSync(ctx)
		return errors.New(tr("the proxy host disappeared; refresh and try again", "host proxy zniknął; odśwież i spróbuj ponownie"))
	}
	if !hostBelongsToRow(*existing, *item) {
		return errors.New(tr("the proxy host changed in the Proxy Manager; refresh and try again", "host proxy zmienił się w Proxy Managerze; odśwież i spróbuj ponownie"))
	}
	hostID := existing.ID
	if err = deleteProxyHost(ctx, cfg, hostID); err != nil {
		return err
	}
	_ = requestSync(ctx)
	ctx.Result["action"] = "deleted"
	ctx.Result["hostId"] = hostID
	ctx.Result["container"] = container
	return nil
}

func hostBelongsToRow(host proxyHost, item row) bool {
	if item.TargetHost != "" && item.TargetPort > 0 && forwardMatches(host, item.Scheme, item.TargetHost, item.TargetPort) {
		return true
	}
	known := make(map[string]bool)
	known[normalizeDomain(item.Domain)] = true
	for _, alias := range item.Aliases {
		known[normalizeDomain(alias)] = true
	}
	for _, domain := range host.DomainNames {
		if known[normalizeDomain(domain)] {
			return true
		}
	}
	return false
}
