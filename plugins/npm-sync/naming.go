package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// primaryContainers picks the suggested container for each compose project.
func primaryContainers(cfg settings, containers []container, overrides map[string]override) map[string]bool {
	result := make(map[string]bool)
	groups := make(map[string][]container)
	for _, c := range containers {
		name := containerPrimaryName(c)
		project := sanitizeLabel(c.Labels[composeProjectLabel])
		if project == "" {
			result[name] = true
			continue
		}
		groups[project] = append(groups[project], c)
	}
	for project, members := range groups {
		var eligible []container
		for _, c := range members {
			name := containerPrimaryName(c)
			manual, hasManual := overrides[name]
			if containerEligible(c, cfg, hasManual, manual) {
				eligible = append(eligible, c)
			}
		}
		switch len(eligible) {
		case 0:
			for _, c := range members {
				result[containerPrimaryName(c)] = true
			}
		case 1:
			result[containerPrimaryName(eligible[0])] = true
		default:
			found := false
			for _, c := range eligible {
				if sanitizeLabel(containerPrimaryName(c)) == project {
					result[containerPrimaryName(c)] = true
					found = true
				}
			}
			if !found {
				for _, c := range eligible {
					result[containerPrimaryName(c)] = true
				}
			}
		}
	}
	return result
}

func labelEnabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

func explicitOptIn(c container, cfg settings, hasManual bool, manual override) bool {
	if hasManual {
		if strings.TrimSpace(manual.Host) != "" || len(manual.Aliases) > 0 || manual.Port > 0 {
			return true
		}
		if strings.TrimSpace(manual.Scheme) != "" && !strings.EqualFold(strings.TrimSpace(manual.Scheme), cfg.Scheme) {
			return true
		}
	}
	if labelEnabled(c.Labels[labelEnable]) {
		return true
	}
	for _, key := range []string{labelHost, labelDomain, labelPort, labelScheme} {
		if strings.TrimSpace(c.Labels[key]) != "" {
			return true
		}
	}
	return false
}

func containerPrimaryName(c container) string {
	for _, name := range c.Names {
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		if name != "" {
			return name
		}
	}
	if len(c.ID) >= 12 {
		return c.ID[:12]
	}
	return cmp.Or(c.ID, "container")
}

func labelDisabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "false", "0", "no", "off":
		return true
	default:
		return false
	}
}

func desiredDomain(c container, cfg settings, hasManual bool, manual override, defaultLabel string) (string, error) {
	if hasManual && strings.TrimSpace(manual.Host) != "" {
		return parseDomainInput(manual.Host, cfg.Zone)
	}
	if value := strings.TrimSpace(c.Labels[labelDomain]); value != "" {
		return parseDomainInput(value, cfg.Zone)
	}
	if value := strings.TrimSpace(c.Labels[labelHost]); value != "" {
		return parseDomainInput(value, cfg.Zone)
	}
	label := defaultLabel
	if !validLabel.MatchString(label) {
		return "", fmt.Errorf(tr("cannot derive a hostname from container name %q; set arcane.proxy.host", "nie można localappiczyć nazwy hosta z nazwy kontenera %q; ustaw arcane.proxy.host"), containerPrimaryName(c))
	}
	return label + "." + cfg.Zone, nil
}

var genericServices = map[string]bool{
	"app": true, "api": true, "server": true, "web": true, "worker": true,
	"db": true, "database": true, "redis": true, "cache": true, "proxy": true,
}

// defaultLabels chooses the host label for each container. A compose container
// named <project>-<service>-1 uses the project name when it is the only web
// container in that project, so tools-tools-1 becomes tools. Other compose
// containers fall back to their service name when the project name is taken.
func defaultLabels(cfg settings, containers []container, overrides map[string]override) map[string]string {
	type info struct {
		name     string
		base     string
		project  string
		service  string
		eligible bool
	}
	infos := make([]info, 0, len(containers))
	projectCandidates := make(map[string]int)
	projectNames := make(map[string]bool)
	for _, c := range containers {
		name := containerPrimaryName(c)
		base := sanitizeLabel(name)
		project := sanitizeLabel(c.Labels[composeProjectLabel])
		service := sanitizeLabel(c.Labels[composeServiceLabel])
		manual, hasManual := overrides[name]
		item := info{name: name, base: base, project: project, service: service, eligible: containerEligible(c, cfg, hasManual, manual)}
		infos = append(infos, item)
		if project != "" {
			if base == project {
				projectNames[project] = true
			}
			if base != project && strings.HasPrefix(base, project+"-") && item.eligible && validLabel.MatchString(project) {
				projectCandidates[project]++
			}
		}
	}
	baseNames := make(map[string]bool, len(infos))
	for _, item := range infos {
		baseNames[item.base] = true
	}
	result := make(map[string]string, len(infos))
	for _, item := range infos {
		label := item.base
		if item.eligible && item.project != "" && validLabel.MatchString(item.project) && item.base != item.project &&
			strings.HasPrefix(item.base, item.project+"-") {
			if projectCandidates[item.project] == 1 && !projectNames[item.project] && !baseNames[item.project] {
				label = item.project
			} else if item.service != "" && validLabel.MatchString(item.service) && !genericServices[item.service] &&
				!baseNames[item.service] && !projectNames[item.service] {
				label = item.service
			}
		}
		result[item.name] = label
	}
	return result
}

// containerEligible reports whether the container is a likely web candidate in this mode.
func containerEligible(c container, cfg settings, hasManual bool, manual override) bool {
	if labelDisabled(c.Labels[labelEnable]) || (hasManual && manual.Disabled) {
		return false
	}
	if hasManual && manual.Port > 0 {
		return true
	}
	ports := tcpPrivatePorts(c.Ports)
	if cfg.Mode == "container" {
		return len(ports) > 0
	}
	for _, port := range ports {
		if publishedPort(c, port) > 0 {
			return true
		}
	}
	return false
}

func desiredAliases(primary string, cfg settings, hasManual bool, manual override) ([]string, error) {
	if !hasManual {
		return nil, nil
	}
	result := make([]string, 0, len(manual.Aliases))
	for _, raw := range manual.Aliases {
		alias, err := parseDomainInput(raw, cfg.Zone)
		if err != nil {
			return result, err
		}
		if alias == primary || slices.Contains(result, alias) {
			continue
		}
		result = append(result, alias)
	}
	return result, nil
}
