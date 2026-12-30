package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"getarcane.dev/types/v3/plugin"
)

// checkDomains reports whether the given subdomains are free in the Proxy
// Manager and in Arcane. It uses the last sync result.
func checkDomains(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	current := last.Load()
	if current == nil {
		return errors.New(tr("run sync first", "najpierw wykonaj synchronizację"))
	}
	zone := current.Zone
	if raw, err := rawSettings(ctx); err == nil {
		if cfg, parseErr := parseSettings(raw); parseErr == nil {
			zone = cfg.Zone
		}
	}
	if zone == "" {
		return errors.New(tr("run sync first", "najpierw wykonaj synchronizację"))
	}
	exclude, _ := ctx.Params["container"].(string)
	inputs := collectDomainInputs(ctx.Params)
	ctx.Result["domains"] = checkDomainList(zone, inputs, strings.TrimSpace(exclude), current.hosts, current.Containers)
	return nil
}

func collectDomainInputs(params map[string]any) []string {
	var result []string
	appendValue := func(value any) {
		for _, item := range aliasesFromParams(value) {
			item = strings.TrimSpace(item)
			if item != "" {
				result = append(result, item)
			}
		}
	}
	if value, ok := params["domains"]; ok {
		appendValue(value)
	}
	if value, ok := params["domain"]; ok {
		appendValue(value)
	}
	return result
}

func ownHostIDsFor(rows []row, excludeContainer string) map[int]bool {
	result := make(map[int]bool)
	if excludeContainer == "" {
		return result
	}
	for _, item := range rows {
		if item.Container != excludeContainer || item.NpmHostID == 0 {
			continue
		}
		if item.State == stateExists || item.State == stateDiffers {
			result[item.NpmHostID] = true
		}
	}
	return result
}

func checkDomainList(zone string, inputs []string, excludeContainer string, hosts []proxyHost, rows []row) []domainCheck {
	results := make([]domainCheck, 0, len(inputs))
	for _, input := range inputs {
		result := domainCheck{Input: input}
		domain, err := parseDomainInput(input, zone)
		if err != nil {
			result.Reason = err.Error()
			results = append(results, result)
			continue
		}
		result.Domain = domain

		ownHostIDs := ownHostIDsFor(rows, excludeContainer)
		var hostIDs []int
		var ownHost *proxyHost
		for _, host := range hosts {
			for _, name := range host.DomainNames {
				if normalizeDomain(name) != domain {
					continue
				}
				if ownHostIDs[host.ID] {
					copied := host
					ownHost = &copied
				} else {
					hostIDs = append(hostIDs, host.ID)
					result.NpmHostID = host.ID
					result.NpmTarget = formatTarget(host.ForwardScheme, host.ForwardHost, host.ForwardPort)
				}
				break
			}
		}
		if len(hostIDs) > 0 {
			parts := make([]string, 0, len(hostIDs))
			for _, id := range hostIDs {
				parts = append(parts, "#"+strconv.Itoa(id))
			}
			result.Reason = tr("used by Proxy Manager host ", "użyta przez host Proxy Managera ") + strings.Join(parts, ", ")
			if result.NpmTarget != "" {
				result.Reason += " (" + result.NpmTarget + ")"
			}
			results = append(results, result)
			continue
		}
		if ownHost != nil {
			result.Available = true
			result.NpmHostID = ownHost.ID
			result.NpmTarget = formatTarget(ownHost.ForwardScheme, ownHost.ForwardHost, ownHost.ForwardPort)
			result.Reason = fmt.Sprintf(tr("already on this container's proxy host #%d (%s)", "już na hoście Proxy Managera tego kontenera #%d (%s)"), ownHost.ID, result.NpmTarget)
			results = append(results, result)
			continue
		}

		var owners []string
		for _, item := range rows {
			if item.State == stateInvalid || item.State == stateDisabled || item.State == stateExternal {
				continue
			}
			if excludeContainer != "" && item.Container == excludeContainer {
				continue
			}
			for _, name := range append([]string{item.Domain}, item.Aliases...) {
				if name != "" && normalizeDomain(name) == domain {
					owners = append(owners, item.Container)
					break
				}
			}
		}
		if len(owners) > 0 {
			result.Container = owners[0]
			result.Reason = tr("used by container ", "używa jej kontener ") + strings.Join(owners, ", ")
			results = append(results, result)
			continue
		}

		result.Available = true
		result.Reason = tr("free", "wolna")
		results = append(results, result)
	}
	return results
}
