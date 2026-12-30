package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// previewRows builds the read-only report from the running containers, the
// current Proxy Manager hosts and the manual overrides. It has no side effects.
func previewRows(cfg settings, containers []container, hosts []proxyHost, overrides map[string]override) []row {
	byDomain := make(map[string][]proxyHost)
	byTarget := make(map[string][]proxyHost)
	for _, host := range hosts {
		for _, domain := range host.DomainNames {
			key := normalizeDomain(domain)
			if key == "" {
				continue
			}
			byDomain[key] = append(byDomain[key], host)
		}
		byTarget[targetKey(host.ForwardScheme, host.ForwardHost, host.ForwardPort)] = append(
			byTarget[targetKey(host.ForwardScheme, host.ForwardHost, host.ForwardPort)], host,
		)
	}
	defaults := defaultLabels(cfg, containers, overrides)
	primaries := primaryContainers(cfg, containers, overrides)

	sorted := slices.Clone(containers)
	slices.SortFunc(sorted, func(a, b container) int {
		return cmp.Compare(containerPrimaryName(a), containerPrimaryName(b))
	})

	rows := make([]row, 0, len(sorted))
	for _, c := range sorted {
		name := containerPrimaryName(c)
		manual, hasManual := overrides[name]
		item := row{
			Container:   name,
			Project:     c.Labels[composeProjectLabel],
			Image:       c.Image,
			Scheme:      cfg.Scheme,
			PortOptions: buildPortOptions(c),
		}
		if hasManual {
			copied := manual
			copied.Aliases = slices.Clone(manual.Aliases)
			item.Override = &copied
		}

		disabled := labelDisabled(c.Labels[labelEnable]) || (hasManual && manual.Disabled)
		if disabled {
			if domain, err := desiredDomain(c, cfg, hasManual, manual, defaults[name]); err == nil {
				item.Domain = domain
			}
			item.State = stateDisabled
			if hasManual && manual.Disabled {
				item.Detail = tr("skipped in the plugin settings", "pominięty w ustawieniach pluginu")
			} else {
				item.Detail = tr("arcane.proxy.enable is false", "arcane.proxy.enable ma wartość false")
			}
			rows = append(rows, item)
			continue
		}

		domain, err := desiredDomain(c, cfg, hasManual, manual, defaults[name])
		if err != nil {
			item.State = stateInvalid
			item.Detail = err.Error()
			rows = append(rows, item)
			continue
		}
		item.Domain = domain

		aliases, aliasErr := desiredAliases(domain, cfg, hasManual, manual)
		if aliasErr != nil {
			item.Aliases = aliases
			item.State = stateInvalid
			item.Detail = aliasErr.Error()
			rows = append(rows, item)
			continue
		}
		item.Aliases = aliases

		// A compose project with several web containers only suggests its primary
		// service. Other services stay hidden until edited or enabled with a label.
		if !primaries[name] && containerEligible(c, cfg, hasManual, manual) && !explicitOptIn(c, cfg, hasManual, manual) {
			item.State = stateSecondary
			item.Detail = fmt.Sprintf(tr("secondary service in compose project %s; edit to add a proxy host", "drugorzędny serwis w projekcie compose %s; edytuj, aby dodać host proxy"), c.Labels[composeProjectLabel])
			rows = append(rows, item)
			continue
		}

		schemeExplicit := false
		scheme := cfg.Scheme
		if value := strings.ToLower(strings.TrimSpace(c.Labels[labelScheme])); value != "" {
			scheme = value
			schemeExplicit = true
		}
		if hasManual && strings.TrimSpace(manual.Scheme) != "" {
			scheme = strings.ToLower(strings.TrimSpace(manual.Scheme))
			schemeExplicit = true
		}
		if scheme != "http" && scheme != "https" {
			item.State = stateInvalid
			item.Detail = tr("arcane.proxy.scheme must be http or https", "arcane.proxy.scheme musi mieć wartość http lub https")
			rows = append(rows, item)
			continue
		}

		ip, networkName := selectContainerIP(c, cfg.Network)
		item.ContainerIP = ip
		item.Network = networkName

		domains := append([]string{item.Domain}, item.Aliases...)
		knownHost, hasKnownHost := uniqueHostForDomains(domains, byDomain)

		port, portErr := choosePort(c, hasManual, manual)
		if portErr != nil {
			if hasKnownHost {
				if resolved, ok := resolvePortForHost(c, cfg, knownHost, ip); ok {
					port, portErr = resolved, nil
					if !schemeExplicit && isHTTPSCheme(knownHost.ForwardScheme) {
						scheme = strings.ToLower(knownHost.ForwardScheme)
					}
				} else {
					// The domain belongs to an existing Proxy Manager host that does not point at this container
					// (for example device.example.com -> https://192.0.2.1:443, another device).
					item.Scheme = scheme
					item.State = stateExternal
					item.NpmHostID = knownHost.ID
					item.NpmTarget = formatTarget(knownHost.ForwardScheme, knownHost.ForwardHost, knownHost.ForwardPort)
					item.NpmDomains = slices.Clone(knownHost.DomainNames)
					item.Detail = fmt.Sprintf(tr("Proxy Manager host #%d already uses this domain for another target: %s", "Host Proxy Managera #%d używa już tej domeny dla innego celu: %s"), knownHost.ID, item.NpmTarget)
					rows = append(rows, item)
					continue
				}
			} else if resolved, host, ok := resolvePortByTarget(c, cfg, hosts, ip); ok {
				port, portErr = resolved, nil
				if !schemeExplicit && isHTTPSCheme(host.ForwardScheme) {
					scheme = strings.ToLower(host.ForwardScheme)
				}
			}
		}
		if portErr != nil {
			item.Scheme = scheme
			item.State = portErr.state
			item.Detail = portErr.detail
			rows = append(rows, item)
			continue
		}
		item.ContainerPort = port

		if cfg.Mode == "container" {
			if ip == "" {
				item.Scheme = scheme
				item.State = stateNoIP
				if networkName != "" {
					item.Detail = fmt.Sprintf(tr("container has no IP on network %q", "kontener nie ma IP w sieci %q"), networkName)
				} else {
					item.Detail = tr("container has no network IP address", "kontener nie ma adresu IP")
				}
				rows = append(rows, item)
				continue
			}
			item.TargetHost = ip
			item.TargetPort = port
		} else {
			published := publishedPort(c, port)
			if published == 0 {
				item.Scheme = scheme
				item.State = stateNotPublished
				item.Detail = fmt.Sprintf(tr("container port %d is not published on the host", "port kontenera %d nie jest opublikowany na hoście"), port)
				rows = append(rows, item)
				continue
			}
			item.PublishedPort = published
			item.TargetHost = cfg.HostAddress
			item.TargetPort = published
		}

		// When the scheme was not set explicitly, follow an existing Proxy Manager host that
		// already uses this domain and points to the same container target.
		if hasKnownHost && !schemeExplicit && isHTTPSCheme(knownHost.ForwardScheme) &&
			hostTargetMatches(knownHost, item.TargetHost, item.TargetPort) {
			scheme = strings.ToLower(knownHost.ForwardScheme)
		}
		item.Scheme = scheme

		compareHost(&item, []string{item.Domain}, item.Aliases, byDomain, byTarget, scheme)
		rows = append(rows, item)
	}

	// Two containers (or their aliases) that resolve to the same domain cannot both own it.
	owners := make(map[string][]int)
	for index, item := range rows {
		if item.State == stateInvalid || item.State == stateDisabled || item.State == stateSecondary || item.State == stateExternal {
			continue
		}
		for _, domain := range append([]string{item.Domain}, item.Aliases...) {
			if domain == "" {
				continue
			}
			owners[domain] = append(owners[domain], index)
		}
	}
	for domain, indexes := range owners {
		if len(indexes) < 2 {
			continue
		}
		for _, index := range indexes {
			others := make([]string, 0, len(indexes)-1)
			for _, other := range indexes {
				if other != index {
					others = append(others, rows[other].Container)
				}
			}
			detail := fmt.Sprintf(tr("domain %s is also used by %s", "domena %s jest też używana przez %s"), domain, strings.Join(others, ", "))
			if rows[index].Detail != "" {
				detail = rows[index].Detail + "; " + detail
			}
			rows[index].State = stateDuplicate
			rows[index].Detail = detail
		}
	}
	return rows
}

// compareHost checks the desired domains and forward target against the Proxy Manager
// proxy hosts. Every desired domain must belong to the same proxy host.
func compareHost(item *row, domains, aliases []string, byDomain, byTarget map[string][]proxyHost, scheme string) {
	allDomains := append(slices.Clone(domains), aliases...)
	matched := make(map[int]proxyHost)
	missing := make([]string, 0, len(allDomains))
	for _, domain := range allDomains {
		hosts := byDomain[domain]
		if len(hosts) == 0 {
			missing = append(missing, domain)
			continue
		}
		for _, host := range hosts {
			matched[host.ID] = host
		}
	}
	switch len(matched) {
	case 0:
		// No host uses the derived names, but the Proxy Manager may already forward the same target
		// under another domain (for example docker.example.com for a compose project).
		targetHosts := byTarget[targetKey(scheme, item.TargetHost, item.TargetPort)]
		switch len(targetHosts) {
		case 0:
			item.State = statePending
		case 1:
			host := targetHosts[0]
			item.State = stateExists
			item.NpmHostID = host.ID
			item.NpmTarget = formatTarget(host.ForwardScheme, host.ForwardHost, host.ForwardPort)
			item.NpmDomains = slices.Clone(host.DomainNames)
			item.Detail = tr("matched by target; Proxy Manager domains: ", "dopasowany po celu; domeny Proxy Managera: ") + strings.Join(host.DomainNames, ", ")
		default:
			item.State = stateDuplicate
			ids := make([]int, 0, len(targetHosts))
			for _, host := range targetHosts {
				ids = append(ids, host.ID)
			}
			slices.Sort(ids)
			parts := make([]string, 0, len(ids))
			for _, id := range ids {
				parts = append(parts, "#"+strconv.Itoa(id))
			}
			item.Detail = fmt.Sprintf(tr("multiple Proxy Manager hosts point to %s: %s", "wiele hostów Proxy Managera wskazuje na %s: %s"), formatTarget(scheme, item.TargetHost, item.TargetPort), strings.Join(parts, ", "))
		}
		return
	case 1:
	default:
		item.State = stateDuplicate
		ids := make([]int, 0, len(matched))
		for id := range matched {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		parts := make([]string, 0, len(ids))
		for _, id := range ids {
			parts = append(parts, "#"+strconv.Itoa(id))
		}
		for _, domain := range allDomains {
			if hosts := byDomain[domain]; len(hosts) > 0 {
				host := hosts[0]
				item.NpmHostID = host.ID
				item.NpmTarget = formatTarget(host.ForwardScheme, host.ForwardHost, host.ForwardPort)
				break
			}
		}
		item.Detail = tr("domains are spread across multiple Proxy Manager hosts: ", "domeny są rozdzielone między kilka hostów Proxy Managera: ") + strings.Join(parts, ", ")
		return
	}

	host := matched[firstKey(matched)]
	item.NpmHostID = host.ID
	item.NpmTarget = formatTarget(host.ForwardScheme, host.ForwardHost, host.ForwardPort)
	item.NpmDomains = slices.Clone(host.DomainNames)

	// Only domains that are missing from the host need attention.
	missing = missing[:0]
	present := make(map[string]bool, len(host.DomainNames))
	for _, domain := range host.DomainNames {
		present[normalizeDomain(domain)] = true
	}
	for _, domain := range allDomains {
		if !present[domain] {
			missing = append(missing, domain)
		}
	}

	var details []string
	if !forwardMatches(host, scheme, item.TargetHost, item.TargetPort) {
		details = append(details, fmt.Sprintf(tr("Proxy Manager host #%d points to %s", "Host Proxy Managera #%d wskazuje na %s"), host.ID, item.NpmTarget))
	}
	if len(missing) > 0 {
		details = append(details, fmt.Sprintf(tr("Proxy Manager host #%d is missing domains: %s", "Hostowi Proxy Managera #%d brakuje domen: %s"), host.ID, strings.Join(missing, ", ")))
	}
	if len(details) == 0 {
		item.State = stateExists
		return
	}
	item.State = stateDiffers
	item.Detail = strings.Join(details, "; ")
}

func firstKey[V any](values map[int]V) int {
	ids := make([]int, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids[0]
}
