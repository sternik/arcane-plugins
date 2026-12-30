package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"getarcane.dev/types/v3/plugin"
	"getarcane.dev/types/v3/plugin/web"
)

func isHTTPSCheme(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return value == "http" || value == "https"
}

func hostTargetMatches(host proxyHost, targetHost string, targetPort int) bool {
	return strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(targetHost, ".")) &&
		host.ForwardPort == targetPort
}

func uniqueHostForDomains(domains []string, byDomain map[string][]proxyHost) (proxyHost, bool) {
	matched := make(map[int]proxyHost)
	for _, domain := range domains {
		for _, host := range byDomain[domain] {
			matched[host.ID] = host
		}
	}
	if len(matched) != 1 {
		return proxyHost{}, false
	}
	for _, host := range matched {
		return host, true
	}
	return proxyHost{}, false
}

// resolvePortForHost finds the container port that matches an existing Proxy Manager host
// already using the desired domain.
func resolvePortForHost(c container, cfg settings, host proxyHost, containerIP string) (int, bool) {
	ports := tcpPrivatePorts(c.Ports)
	var matches []int
	if cfg.Mode == "container" {
		if !strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(containerIP, ".")) {
			return 0, false
		}
		for _, port := range ports {
			if port == host.ForwardPort {
				matches = append(matches, port)
			}
		}
	} else {
		if !strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(cfg.HostAddress, ".")) {
			return 0, false
		}
		for _, port := range ports {
			if publishedPort(c, port) == host.ForwardPort {
				matches = append(matches, port)
			}
		}
		// A host-network container does not list port mappings, so take the port
		// from the existing Proxy Manager host that already serves this container's domain.
		if len(matches) == 0 && len(ports) == 0 && strings.EqualFold(c.HostConfig.NetworkMode, "host") &&
			host.ForwardPort > 0 && host.ForwardPort <= 65535 {
			return host.ForwardPort, true
		}
	}
	if len(matches) == 1 {
		return matches[0], true
	}
	return 0, false
}

// resolvePortByTarget finds a container port whose forward target matches an
// existing Proxy Manager host under a different domain.
func resolvePortByTarget(c container, cfg settings, hosts []proxyHost, containerIP string) (int, proxyHost, bool) {
	ports := tcpPrivatePorts(c.Ports)
	type candidate struct {
		port int
		host proxyHost
	}
	var matches []candidate
	for _, host := range hosts {
		if !isHTTPSCheme(host.ForwardScheme) {
			continue
		}
		if cfg.Mode == "host" {
			if !strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(cfg.HostAddress, ".")) {
				continue
			}
			for _, port := range ports {
				if publishedPort(c, port) == host.ForwardPort {
					matches = append(matches, candidate{port: port, host: host})
				}
			}
		} else {
			if !strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(containerIP, ".")) {
				continue
			}
			for _, port := range ports {
				if port == host.ForwardPort {
					matches = append(matches, candidate{port: port, host: host})
				}
			}
		}
	}
	if len(matches) == 1 {
		return matches[0].port, matches[0].host, true
	}
	return 0, proxyHost{}, false
}

func buildPortOptions(c container) []portOption {
	ports := tcpPrivatePorts(c.Ports)
	result := make([]portOption, 0, len(ports))
	for _, port := range ports {
		result = append(result, portOption{ContainerPort: port, PublishedPort: publishedPort(c, port)})
	}
	return result
}

func targetKey(scheme, host string, port int) string {
	return strings.ToLower(strings.TrimSpace(scheme)) + "|" +
		strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), ".")) + "|" +
		strconv.Itoa(port)
}

// choosePort returns the container port to forward to. The manual override
// wins, then the label; without either only a single exposed TCP port is unambiguous.
func choosePort(c container, hasManual bool, manual override) (int, *portError) {
	if hasManual && manual.Port != 0 {
		if manual.Port < 1 || manual.Port > 65535 {
			return 0, &portError{state: stateInvalid, detail: fmt.Sprintf(tr("invalid port %d", "nieprawidłowy port %d"), manual.Port)}
		}
		return manual.Port, nil
	}
	privatePorts := tcpPrivatePorts(c.Ports)
	if raw := strings.TrimSpace(c.Labels[labelPort]); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			return 0, &portError{state: stateInvalid, detail: fmt.Sprintf(tr("invalid arcane.proxy.port %q", "nieprawidłowy arcane.proxy.port %q"), raw)}
		}
		return port, nil
	}
	switch len(privatePorts) {
	case 0:
		return 0, &portError{state: stateNoPort, detail: tr("no TCP port exposed; set arcane.proxy.port", "brak wystawionego portu TCP; ustaw arcane.proxy.port")}
	case 1:
		return privatePorts[0], nil
	default:
		return 0, &portError{
			state:  stateAmbiguousPort,
			detail: tr("ports: ", "porty: ") + joinPorts(privatePorts) + tr("; set arcane.proxy.port", "; ustaw arcane.proxy.port"),
		}
	}
}

func tcpPrivatePorts(ports []containerPort) []int {
	seen := make(map[int]bool)
	var result []int
	for _, port := range ports {
		if port.PrivatePort <= 0 || (port.Type != "" && port.Type != "tcp") {
			continue
		}
		if !seen[port.PrivatePort] {
			seen[port.PrivatePort] = true
			result = append(result, port.PrivatePort)
		}
	}
	slices.Sort(result)
	return result
}

func joinPorts(ports []int) string {
	parts := make([]string, 0, len(ports))
	for _, port := range ports {
		parts = append(parts, strconv.Itoa(port))
	}
	return strings.Join(parts, ", ")
}

func publishedPort(c container, privatePort int) int {
	if strings.EqualFold(c.HostConfig.NetworkMode, "host") {
		return privatePort
	}
	result := 0
	for _, port := range c.Ports {
		if port.PrivatePort != privatePort || (port.Type != "" && port.Type != "tcp") || port.PublicPort <= 0 {
			continue
		}
		if result == 0 || port.PublicPort < result {
			result = port.PublicPort
		}
	}
	return result
}

func selectContainerIP(c container, network string) (string, string) {
	names := make([]string, 0, len(c.NetworkSettings.Networks))
	for name := range c.NetworkSettings.Networks {
		names = append(names, name)
	}
	slices.Sort(names)

	pick := func(name string) string {
		endpoint := c.NetworkSettings.Networks[name]
		if address := validAddress(endpoint.IPv4); address != "" {
			return address
		}
		return validAddress(endpoint.IPv6)
	}

	if network != "" {
		if _, ok := c.NetworkSettings.Networks[network]; !ok {
			return "", network
		}
		return pick(network), network
	}
	for _, name := range names {
		if address := validAddress(c.NetworkSettings.Networks[name].IPv4); address != "" {
			return address, name
		}
	}
	for _, name := range names {
		if address := validAddress(c.NetworkSettings.Networks[name].IPv6); address != "" {
			return address, name
		}
	}
	return "", ""
}

func validAddress(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return ""
	}
	return addr.String()
}

func formatTarget(scheme, host string, port int) string {
	return fmt.Sprintf("%s://%s:%d", scheme, host, port)
}

func forwardMatches(host proxyHost, scheme, targetHost string, targetPort int) bool {
	return strings.EqualFold(host.ForwardScheme, scheme) &&
		strings.EqualFold(strings.TrimSuffix(host.ForwardHost, "."), strings.TrimSuffix(targetHost, ".")) &&
		host.ForwardPort == targetPort
}

// running returns the running containers from Arcane.
func running(ctx plugin.Context) ([]container, error) {
	resp, err := web.Open(ctx, plugin.Request{
		Operation: "list-containers",
		Query:     map[string]string{"status": "running", "limit": "-1"},
	})
	if err != nil {
		return nil, fmt.Errorf(tr("list containers: %w", "lista kontenerów: %w"), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusForbidden && ctx.Invocation() == 0 {
		return nil, errors.New(tr("allow background access with containers:list", "włącz dostęp w tle z uprawnieniem containers:list"))
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(tr("list containers: %s", "lista kontenerów: %s"), resp.Status)
	}
	var list struct {
		Data []container `json:"data"`
	}
	if readErr := json.UnmarshalRead(resp.Body, &list); readErr != nil {
		return nil, fmt.Errorf(tr("list containers: %w", "lista kontenerów: %w"), readErr)
	}
	return list.Data, nil
}

// visibleRows drops containers that have no TCP port and no existing host to manage.
func visibleRows(rows []row) []row {
	return slices.DeleteFunc(rows, func(item row) bool {
		return item.State == stateNoPort
	})
}
