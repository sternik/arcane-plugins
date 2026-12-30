package main

import (
	"strings"
	"testing"
)

func makeContainer(name string, privatePort, publicPort int) container {
	c := container{
		ID:     strings.Repeat("a", 12),
		Names:  []string{name},
		Image:  "example/" + name,
		State:  "running",
		Labels: map[string]string{},
	}
	c.HostConfig.NetworkMode = "bridge"
	c.NetworkSettings.Networks = map[string]struct {
		IPv4 string `json:"ipAddress"`
		IPv6 string `json:"globalIPv6Address"`
	}{
		"bridge": {IPv4: "172.18.0.5"},
	}
	if privatePort > 0 {
		c.Ports = append(c.Ports, containerPort{Type: "tcp", PrivatePort: privatePort, PublicPort: publicPort})
	}
	return c
}

func baseSettings() settings {
	return settings{
		URL:         "https://npm.example/api",
		Identity:    "admin@example.com",
		Secret:      "secret",
		Zone:        "example.com",
		Mode:        "host",
		HostAddress: "192.0.2.10",
		Scheme:      "http",
	}
}

func TestPreviewRowsHostMode(t *testing.T) {
	cfg := baseSettings()
	containers := []container{makeContainer("app", 80, 8080)}

	rows := previewRows(cfg, containers, nil, nil)
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	item := rows[0]
	if item.Domain != "app.example.com" {
		t.Errorf("domain = %q", item.Domain)
	}
	if item.State != statePending {
		t.Errorf("state = %q, want %q", item.State, statePending)
	}
	if item.TargetHost != "192.0.2.10" || item.TargetPort != 8080 {
		t.Errorf("target = %s:%d", item.TargetHost, item.TargetPort)
	}
	if item.ContainerIP != "172.18.0.5" || item.ContainerPort != 80 || item.PublishedPort != 8080 {
		t.Errorf("container details = %+v", item)
	}

	hosts := []proxyHost{{
		ID:            7,
		DomainNames:   []string{"app.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   8080,
	}}
	rows = previewRows(cfg, containers, hosts, nil)
	if rows[0].State != stateExists {
		t.Errorf("state = %q, want %q", rows[0].State, stateExists)
	}
	if rows[0].NpmHostID != 7 || rows[0].NpmTarget != "http://192.0.2.10:8080" {
		t.Errorf("npm host = %d %q", rows[0].NpmHostID, rows[0].NpmTarget)
	}

	hosts[0].ForwardPort = 9999
	rows = previewRows(cfg, containers, hosts, nil)
	if rows[0].State != stateDiffers {
		t.Errorf("state = %q, want %q", rows[0].State, stateDiffers)
	}
	if !strings.Contains(rows[0].Detail, "http://192.0.2.10:9999") {
		t.Errorf("detail = %q", rows[0].Detail)
	}
}

func TestPreviewRowsErrors(t *testing.T) {
	cfg := baseSettings()

	unpublished := makeContainer("api", 3000, 0)
	rows := previewRows(cfg, []container{unpublished}, nil, nil)
	if rows[0].State != stateNotPublished {
		t.Errorf("unpublished state = %q, want %q", rows[0].State, stateNotPublished)
	}

	noPort := makeContainer("worker", 0, 0)
	rows = previewRows(cfg, []container{noPort}, nil, nil)
	if rows[0].State != stateNoPort {
		t.Errorf("no port state = %q, want %q", rows[0].State, stateNoPort)
	}

	multi := makeContainer("web", 80, 8080)
	multi.Ports = append(multi.Ports, containerPort{Type: "tcp", PrivatePort: 443, PublicPort: 8443})
	rows = previewRows(cfg, []container{multi}, nil, nil)
	if rows[0].State != stateAmbiguousPort {
		t.Errorf("ambiguous state = %q, want %q", rows[0].State, stateAmbiguousPort)
	}
	if !strings.Contains(rows[0].Detail, "80, 443") {
		t.Errorf("detail = %q", rows[0].Detail)
	}

	multi.Labels[labelPort] = "443"
	rows = previewRows(cfg, []container{multi}, nil, nil)
	if rows[0].State != statePending || rows[0].ContainerPort != 443 || rows[0].TargetPort != 8443 {
		t.Errorf("label port row = %+v", rows[0])
	}

	Disabled := makeContainer("db", 5432, 5432)
	Disabled.Labels[labelEnable] = "false"
	rows = previewRows(cfg, []container{Disabled}, nil, nil)
	if rows[0].State != stateDisabled {
		t.Errorf("disabled state = %q", rows[0].State)
	}
}

func TestPreviewRowsContainerMode(t *testing.T) {
	cfg := baseSettings()
	cfg.Mode = "container"
	cfg.Network = "proxy"
	c := makeContainer("app", 3000, 13000)
	c.NetworkSettings.Networks["proxy"] = struct {
		IPv4 string `json:"ipAddress"`
		IPv6 string `json:"globalIPv6Address"`
	}{IPv4: "172.20.0.10"}

	rows := previewRows(cfg, []container{c}, nil, nil)
	if rows[0].State != statePending {
		t.Errorf("state = %q, detail = %q", rows[0].State, rows[0].Detail)
	}
	if rows[0].TargetHost != "172.20.0.10" || rows[0].TargetPort != 3000 {
		t.Errorf("target = %s:%d", rows[0].TargetHost, rows[0].TargetPort)
	}

	cfg.Network = "missing"
	rows = previewRows(cfg, []container{c}, nil, nil)
	if rows[0].State != stateNoIP {
		t.Errorf("state = %q, want %q", rows[0].State, stateNoIP)
	}
}

func TestPreviewRowsLabelsAndDuplicates(t *testing.T) {
	cfg := baseSettings()
	c := makeContainer("my_app", 80, 8080)
	c.Labels[labelHost] = "portal"
	c.Labels[labelScheme] = "https"
	rows := previewRows(cfg, []container{c}, nil, nil)
	if rows[0].Domain != "portal.example.com" {
		t.Errorf("domain = %q", rows[0].Domain)
	}
	if rows[0].Scheme != "https" || rows[0].TargetHost != "192.0.2.10" || rows[0].TargetPort != 8080 {
		t.Errorf("row = %+v", rows[0])
	}

	c.Labels[labelDomain] = "app.other.example"
	rows = previewRows(cfg, []container{c}, nil, nil)
	if rows[0].State != stateInvalid {
		t.Errorf("outside zone state = %q", rows[0].State)
	}

	first := makeContainer("app", 80, 8080)
	second := makeContainer("api", 80, 8081)
	second.Labels[labelHost] = "app"
	rows = previewRows(cfg, []container{first, second}, nil, nil)
	for _, item := range rows {
		if item.State != stateDuplicate {
			t.Errorf("%s state = %q, want %q", item.Container, item.State, stateDuplicate)
		}
	}

	hosts := []proxyHost{
		{ID: 1, DomainNames: []string{"app.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8080},
		{ID: 2, DomainNames: []string{"app.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8081},
	}
	rows = previewRows(cfg, []container{makeContainer("app", 80, 8080)}, hosts, nil)
	if rows[0].State != stateDuplicate || !strings.Contains(rows[0].Detail, "#1, #2") {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestParseSettings(t *testing.T) {
	raw := map[string]any{
		"url":         "https://proxy.example.com/",
		"identity":    " admin@example.com ",
		"secret":      "pass",
		"zone":        "EXAMPLE.COM.",
		"mode":        "host",
		"hostAddress": "192.0.2.10",
	}
	cfg, err := parseSettings(raw)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.URL != "https://proxy.example.com/api" {
		t.Errorf("url = %q", cfg.URL)
	}
	if cfg.Zone != "example.com" || cfg.Identity != "admin@example.com" {
		t.Errorf("cfg = %+v", cfg)
	}
	if cfg.Scheme != "http" {
		t.Errorf("scheme = %q", cfg.Scheme)
	}

	raw["url"] = "https://proxy.example.com/api"
	if cfg, err = parseSettings(raw); err != nil || cfg.URL != "https://proxy.example.com/api" {
		t.Errorf("url kept = %q, err = %v", cfg.URL, err)
	}

	containerMode := map[string]any{
		"url":      "http://npm:81/api",
		"identity": "a@b.c",
		"secret":   "x",
		"zone":     "example.com",
		"mode":     "container",
	}
	if _, err := parseSettings(containerMode); err != nil {
		t.Errorf("container mode without host address: %v", err)
	}

	delete(raw, "hostAddress")
	if cfg, err = parseSettings(raw); err != nil || cfg.HostAddress != "" {
		t.Errorf("empty host address should be accepted for auto-detection: cfg=%+v err=%v", cfg, err)
	}

	bad := map[string]any{"url": "https://npm", "identity": "a", "secret": "b", "zone": "example.com", "unknown": true}
	if _, err := parseSettings(bad); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("unknown setting err = %v", err)
	}
}

func TestPreviewRowsOverrideAliasesAndPort(t *testing.T) {
	cfg := baseSettings()
	c := makeContainer("app_server", 0, 0)
	c.Ports = []containerPort{
		{Type: "tcp", PrivatePort: 80, PublicPort: 8080},
		{Type: "tcp", PrivatePort: 443, PublicPort: 8443},
	}
	overrides := map[string]override{
		"app_server": {Host: "app", Aliases: []string{"photos", "zdjęcia"}, Port: 443},
	}

	rows := previewRows(cfg, []container{c}, nil, overrides)
	if len(rows) != 1 {
		t.Fatalf("got %d rows", len(rows))
	}
	item := rows[0]
	if item.State != statePending {
		t.Fatalf("state = %q, detail = %q", item.State, item.Detail)
	}
	if item.Domain != "app.example.com" {
		t.Errorf("domain = %q", item.Domain)
	}
	if len(item.Aliases) != 2 || item.Aliases[0] != "photos.example.com" || item.Aliases[1] != "zdjecia.example.com" {
		t.Errorf("aliases = %v", item.Aliases)
	}
	if item.ContainerPort != 443 || item.PublishedPort != 8443 || item.TargetPort != 8443 {
		t.Errorf("ports: container=%d published=%d target=%d", item.ContainerPort, item.PublishedPort, item.TargetPort)
	}
	if item.Override == nil || item.Override.Host != "app" {
		t.Errorf("override = %+v", item.Override)
	}

	// Existing host with only part of the domains needs an update.
	hosts := []proxyHost{{
		ID:            9,
		DomainNames:   []string{"app.example.com", "photos.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   8443,
	}}
	rows = previewRows(cfg, []container{c}, hosts, overrides)
	if rows[0].State != stateDiffers || !strings.Contains(rows[0].Detail, "zdjecia.example.com") {
		t.Errorf("state = %q, detail = %q", rows[0].State, rows[0].Detail)
	}

	hosts[0].DomainNames = append(hosts[0].DomainNames, "zdjecia.example.com")
	rows = previewRows(cfg, []container{c}, hosts, overrides)
	if rows[0].State != stateExists {
		t.Errorf("state = %q, detail = %q", rows[0].State, rows[0].Detail)
	}

	// An alias owned by another proxy host is a conflict.
	hosts = append(hosts, proxyHost{
		ID:            10,
		DomainNames:   []string{"photos.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   9000,
	})
	rows = previewRows(cfg, []container{c}, hosts, overrides)
	if rows[0].State != stateDuplicate || !strings.Contains(rows[0].Detail, "#9, #10") {
		t.Errorf("state = %q, detail = %q", rows[0].State, rows[0].Detail)
	}
}

func TestPreviewRowsOverrideDisabled(t *testing.T) {
	cfg := baseSettings()
	c := makeContainer("app_database", 5432, 5432)
	overrides := map[string]override{"app_database": {Disabled: true}}
	rows := previewRows(cfg, []container{c}, nil, overrides)
	if rows[0].State != stateDisabled {
		t.Errorf("state = %q, want %q", rows[0].State, stateDisabled)
	}
	if rows[0].Override == nil || !rows[0].Override.Disabled {
		t.Errorf("override = %+v", rows[0].Override)
	}
}

func TestBuildOverride(t *testing.T) {
	next, err := buildOverride(map[string]any{
		"host":     "app",
		"aliases":  []any{"photos", "zdjęcia", "photos"},
		"port":     "443",
		"disabled": false,
	}, "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if next.Host != "app" || next.Port != 443 || next.Disabled {
		t.Errorf("override = %+v", next)
	}
	if len(next.Aliases) != 2 || next.Aliases[0] != "photos" || next.Aliases[1] != "zdjęcia" {
		t.Errorf("aliases = %v", next.Aliases)
	}
	if _, err = buildOverride(map[string]any{"host": "app.other.example"}, "example.com"); err == nil {
		t.Error("expected outside-zone error")
	}
	if _, err = buildOverride(map[string]any{"port": "99999"}, "example.com"); err == nil {
		t.Error("expected invalid port error")
	}
}

func TestParseDomainInputTransliterates(t *testing.T) {
	domain, err := parseDomainInput("zdjęcia", "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if domain != "zdjecia.example.com" {
		t.Errorf("domain = %q, want zdjecia.example.com", domain)
	}
}

func TestDefaultLabelsFromCompose(t *testing.T) {
	cfg := baseSettings()
	containers := []container{
		makeContainer("tools-tools-1", 5001, 5001),
		makeContainer("metrics", 3000, 3000),
		makeContainer("metrics-reports-1", 8888, 8889),
		makeContainer("monitor-server-1", 3000, 0),
		makeContainer("monitor-database-1", 5432, 0),
		makeContainer("media-http-proxy", 6878, 6878),
	}
	// monitor-server-1 also publishes port 8087
	containers[3].Ports = append(containers[3].Ports, containerPort{Type: "tcp", PrivatePort: 8087, PublicPort: 8087})
	tags := []struct{ project, service string }{
		{"tools", "tools"},
		{"metrics", "metrics"},
		{"metrics", "reports"},
		{"monitor", "server"},
		{"monitor", "database"},
		{"media", "media-http-proxy"},
	}
	for i := range containers {
		containers[i].Labels[composeProjectLabel] = tags[i].project
		containers[i].Labels[composeServiceLabel] = tags[i].service
	}
	// localapp uses the host network and has no declared ports, so it keeps its container name.
	localapp := container{
		ID:     strings.Repeat("b", 12),
		Names:  []string{"localapp"},
		Image:  "localapp",
		Labels: map[string]string{composeProjectLabel: "localapp", composeServiceLabel: "localapp"},
	}
	localapp.HostConfig.NetworkMode = "host"
	containers = append(containers, localapp)

	want := map[string]string{
		"tools-tools-1":      "tools.example.com",
		"metrics":            "metrics.example.com",
		"metrics-reports-1":  "reports.example.com",
		"monitor-server-1":   "monitor.example.com",
		"monitor-database-1": "monitor-database-1.example.com",
		"media-http-proxy":   "media.example.com",
		"localapp":           "localapp.example.com",
	}
	rows := previewRows(cfg, containers, nil, nil)
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for _, item := range rows {
		if expected := want[item.Container]; item.Domain != expected {
			t.Errorf("%s domain = %q, want %q", item.Container, item.Domain, expected)
		}
	}
}

func TestTargetMatchAndPortOptions(t *testing.T) {
	cfg := baseSettings()
	app := makeContainer("app_server", 2283, 2283)
	app.Labels[composeProjectLabel] = "app-stack"
	app.Labels[composeServiceLabel] = "app-server"
	hosts := []proxyHost{{
		ID:            6,
		DomainNames:   []string{"app.example.com", "photos.example.com", "zdjecia.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   2283,
	}}
	rows := previewRows(cfg, []container{app}, hosts, nil)
	if rows[0].State != stateExists {
		t.Fatalf("state = %q, detail = %q", rows[0].State, rows[0].Detail)
	}
	if rows[0].NpmHostID != 6 || !strings.Contains(rows[0].Detail, "matched by target") {
		t.Errorf("row = %+v", rows[0])
	}
	if len(rows[0].NpmDomains) != 3 || rows[0].NpmDomains[0] != "app.example.com" {
		t.Errorf("npm domains = %v", rows[0].NpmDomains)
	}
	if len(rows[0].PortOptions) != 1 || rows[0].PortOptions[0].ContainerPort != 2283 || rows[0].PortOptions[0].PublishedPort != 2283 {
		t.Errorf("port options = %+v", rows[0].PortOptions)
	}

	portal := makeContainer("portal", 443, 8444)
	portal.Ports = append(portal.Ports, containerPort{Type: "tcp", PrivatePort: 80, PublicPort: 8081})
	rows = previewRows(cfg, []container{portal}, nil, nil)
	if len(rows[0].PortOptions) != 2 || rows[0].PortOptions[0].ContainerPort != 80 || rows[0].PortOptions[1].PublishedPort != 8444 {
		t.Errorf("portal options = %+v", rows[0].PortOptions)
	}
}

func TestOverrideSchemeAndHostNetworkPort(t *testing.T) {
	cfg := baseSettings()
	hosts := []proxyHost{
		{ID: 25, DomainNames: []string{"localapp.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8840},
		{ID: 13, DomainNames: []string{"dashboard.example.com", "portal.example.com"}, ForwardScheme: "https", ForwardHost: "192.0.2.10", ForwardPort: 8444},
	}

	localapp := container{
		ID:     strings.Repeat("b", 12),
		Names:  []string{"localapp"},
		Image:  "localapp",
		Labels: map[string]string{},
	}
	localapp.HostConfig.NetworkMode = "host"
	overrides := map[string]override{"localapp": {Port: 8840}}
	rows := previewRows(cfg, []container{localapp}, hosts, overrides)
	if rows[0].State != stateExists || rows[0].TargetPort != 8840 {
		t.Errorf("localapp row = %+v", rows[0])
	}

	portal := makeContainer("portal", 443, 8444)
	portal.Ports = append(portal.Ports, containerPort{Type: "tcp", PrivatePort: 80, PublicPort: 8081})
	overrides = map[string]override{"portal": {Port: 443, Scheme: "https"}}
	rows = previewRows(cfg, []container{portal}, hosts, overrides)
	if rows[0].State != stateExists || rows[0].Scheme != "https" {
		t.Errorf("portal row = %+v", rows[0])
	}

	if next, err := buildOverride(map[string]any{"scheme": "https", "port": "443"}, "example.com"); err != nil || next.Scheme != "https" || next.Port != 443 {
		t.Errorf("override = %+v, err = %v", next, err)
	}
	if _, err := buildOverride(map[string]any{"scheme": "ftp"}, "example.com"); err == nil {
		t.Error("expected invalid scheme error")
	}
}

func TestSecondaryComposeServices(t *testing.T) {
	cfg := baseSettings()
	mk := func(name, project, service string, privatePort, publicPort int) container {
		c := makeContainer(name, privatePort, publicPort)
		c.Labels[composeProjectLabel] = project
		c.Labels[composeServiceLabel] = service
		return c
	}
	containers := []container{
		mk("metrics", "metrics", "metrics", 3000, 3000),
		mk("metrics-reports-1", "metrics", "reports", 8888, 8889),
		mk("timeseries", "metrics", "timeseries", 8086, 8086),
		mk("queue", "metrics", "queue", 1883, 1883),
		mk("app_server", "app-stack", "app-server", 2283, 2283),
		mk("app_database", "app-stack", "database", 5432, 0),
	}
	rows := previewRows(cfg, containers, nil, nil)
	byName := map[string]row{}
	for _, item := range rows {
		byName[item.Container] = item
	}
	if byName["metrics"].State != statePending {
		t.Errorf("metrics state = %q", byName["metrics"].State)
	}
	if byName["app_server"].State != statePending {
		t.Errorf("app_server state = %q", byName["app_server"].State)
	}
	for _, name := range []string{"metrics-reports-1", "timeseries", "queue"} {
		if byName[name].State != stateSecondary {
			t.Errorf("%s state = %q, want secondary", name, byName[name].State)
		}
	}
	if byName["app_database"].State != stateNotPublished {
		t.Errorf("app_database state = %q, want not-published", byName["app_database"].State)
	}

	// Editing a secondary service opts it in.
	overrides := map[string]override{"metrics-reports-1": {Host: "worker"}}
	rows = previewRows(cfg, containers, nil, overrides)
	for _, item := range rows {
		if item.Container == "metrics-reports-1" && item.State != statePending {
			t.Errorf("worker with override state = %q", item.State)
		}
	}
}

func TestAutoResolveExistingHosts(t *testing.T) {
	cfg := baseSettings()
	hosts := []proxyHost{
		{ID: 2, DomainNames: []string{"proxy.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 81},
		{ID: 3, DomainNames: []string{"device.example.com"}, ForwardScheme: "https", ForwardHost: "192.0.2.1", ForwardPort: 443},
		{ID: 13, DomainNames: []string{"dashboard.example.com", "portal.example.com"}, ForwardScheme: "https", ForwardHost: "192.0.2.10", ForwardPort: 8444},
		{ID: 25, DomainNames: []string{"localapp.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8840},
		{ID: 33, DomainNames: []string{"monitor.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 8087},
	}

	portal := makeContainer("portal", 443, 8444)
	portal.Ports = append(portal.Ports, containerPort{Type: "tcp", PrivatePort: 80, PublicPort: 8081})
	portal.Labels[composeProjectLabel] = "portal"
	portal.Labels[composeServiceLabel] = "portal"

	monitor := makeContainer("monitor-server-1", 0, 0)
	monitor.Ports = []containerPort{
		{Type: "tcp", PrivatePort: 3000, PublicPort: 0},
		{Type: "tcp", PrivatePort: 8087, PublicPort: 8087},
	}
	monitor.Labels[composeProjectLabel] = "monitor"
	monitor.Labels[composeServiceLabel] = "server"

	nginx := makeContainer("router-app-1", 80, 80)
	nginx.Ports = append(nginx.Ports,
		containerPort{Type: "tcp", PrivatePort: 81, PublicPort: 81},
		containerPort{Type: "tcp", PrivatePort: 443, PublicPort: 443},
	)
	nginx.Labels[composeProjectLabel] = "router"
	nginx.Labels[composeServiceLabel] = "app"

	device := makeContainer("device", 8080, 8080)
	device.Ports = append(device.Ports, containerPort{Type: "tcp", PrivatePort: 8443, PublicPort: 8443})
	device.Labels[composeProjectLabel] = "device"
	device.Labels[composeServiceLabel] = "device"

	localapp := container{ID: strings.Repeat("b", 12), Names: []string{"localapp"}, Image: "localapp", Labels: map[string]string{}}
	localapp.HostConfig.NetworkMode = "host"

	rows := previewRows(cfg, []container{portal, monitor, nginx, device, localapp}, hosts, nil)
	byName := map[string]row{}
	for _, item := range rows {
		byName[item.Container] = item
	}
	if item := byName["portal"]; item.State != stateExists || item.Scheme != "https" || item.ContainerPort != 443 {
		t.Errorf("portal = %+v", item)
	}
	if item := byName["monitor-server-1"]; item.State != stateExists || item.Domain != "monitor.example.com" || item.ContainerPort != 8087 {
		t.Errorf("monitor = %+v", item)
	}
	if item := byName["router-app-1"]; item.State != stateExists || item.ContainerPort != 81 || item.NpmHostID != 2 {
		t.Errorf("nginx = %+v", item)
	}
	if item := byName["device"]; item.State != stateExternal || item.NpmHostID != 3 || !strings.Contains(item.Detail, "192.0.2.1:443") {
		t.Errorf("device = %+v", item)
	}
	if item := byName["localapp"]; item.State != stateExists || item.NpmHostID != 25 || item.ContainerPort != 8840 {
		t.Errorf("localapp = %+v", item)
	}

	// Choosing the custom port makes localapp match the existing host.
	rows = previewRows(cfg, []container{localapp}, hosts, map[string]override{"localapp": {Port: 8840}})
	if rows[0].State != stateExists || rows[0].NpmHostID != 25 {
		t.Errorf("localapp with port = %+v", rows[0])
	}
}

func TestDiffersWhenPortKnown(t *testing.T) {
	cfg := baseSettings()
	c := makeContainer("app", 8080, 8080)
	hosts := []proxyHost{{
		ID:            50,
		DomainNames:   []string{"app.example.com"},
		ForwardScheme: "http",
		ForwardHost:   "192.0.2.10",
		ForwardPort:   9999,
	}}
	rows := previewRows(cfg, []container{c}, hosts, nil)
	if rows[0].State != stateDiffers || rows[0].NpmHostID != 50 || !strings.Contains(rows[0].Detail, "9999") {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestCheckDomainList(t *testing.T) {
	zone := "example.com"
	hosts := []proxyHost{
		{ID: 3, DomainNames: []string{"device.example.com"}, ForwardScheme: "https", ForwardHost: "192.0.2.1", ForwardPort: 443},
	}
	rows := []row{
		{Container: "app_server", Domain: "app.example.com", Aliases: []string{"photos.example.com"}, State: stateExists},
		{Container: "device", Domain: "device.example.com", State: stateExternal},
		{Container: "disabled", Domain: "off.example.com", State: stateDisabled},
	}
	results := checkDomainList(zone, []string{"device", "photos", "new", "bad.other.test", "off", "zdjęcia"}, "device", hosts, rows)
	if len(results) != 6 {
		t.Fatalf("got %d results", len(results))
	}
	byInput := map[string]domainCheck{}
	for _, item := range results {
		byInput[item.Input] = item
	}
	if item := byInput["device"]; item.Available || item.Domain != "device.example.com" || item.NpmHostID != 3 || !strings.Contains(item.Reason, "Proxy Manager host #3") || !strings.Contains(item.Reason, "https://192.0.2.1:443") {
		t.Errorf("device check = %+v", item)
	}
	if item := byInput["photos"]; item.Available || !strings.Contains(item.Reason, "container app_server") {
		t.Errorf("photos check = %+v", item)
	}
	if item := byInput["new"]; !item.Available || item.Domain != "new.example.com" {
		t.Errorf("new check = %+v", item)
	}
	if item := byInput["bad.other.test"]; item.Available {
		t.Errorf("bad check = %+v", item)
	}
	if item := byInput["off"]; !item.Available {
		t.Errorf("disabled container should not block: %+v", item)
	}
	if item := byInput["zdjęcia"]; !item.Available || item.Domain != "zdjecia.example.com" {
		t.Errorf("transliterated check = %+v", item)
	}
}

func TestCheckOwnNpmHostIsAvailable(t *testing.T) {
	hosts := []proxyHost{
		{ID: 6, DomainNames: []string{"app.example.com", "photos.example.com"}, ForwardScheme: "http", ForwardHost: "192.0.2.10", ForwardPort: 2283},
	}
	rows := []row{
		{Container: "app_server", Domain: "app-server.example.com", State: stateExists, NpmHostID: 6},
	}
	results := checkDomainList("example.com", []string{"app", "photos"}, "app_server", hosts, rows)
	for _, item := range results {
		if !item.Available || !strings.Contains(item.Reason, "already on this container") {
			t.Errorf("%s check = %+v", item.Input, item)
		}
	}
	results = checkDomainList("example.com", []string{"app"}, "other", hosts, rows)
	if results[0].Available || !strings.Contains(results[0].Reason, "Proxy Manager host #6") {
		t.Errorf("other container check = %+v", results[0])
	}
}

func TestVisibleRowsDropsNoPort(t *testing.T) {
	rows := []row{
		{Container: "a", State: stateExists},
		{Container: "b", State: stateNoPort},
		{Container: "c", State: stateNotPublished},
	}
	filtered := visibleRows(rows)
	if len(filtered) != 2 || filtered[0].Container != "a" || filtered[1].Container != "c" {
		t.Errorf("filtered = %+v", filtered)
	}
}

func TestInferHostAddress(t *testing.T) {
	hosts := []proxyHost{
		{ForwardHost: "192.0.2.10", ForwardPort: 1},
		{ForwardHost: "192.0.2.10", ForwardPort: 2},
		{ForwardHost: "192.0.2.20", ForwardPort: 3},
		{ForwardHost: "127.0.0.1", ForwardPort: 4},
		{ForwardHost: "localhost", ForwardPort: 5},
	}
	if got := inferHostAddress(hosts); got != "192.0.2.10" {
		t.Errorf("inferHostAddress = %q", got)
	}
	if got := inferHostAddress(nil); got != "" {
		t.Errorf("inferHostAddress(nil) = %q", got)
	}
}

func TestLanguageSwitching(t *testing.T) {
	setLanguage("en")
	if got := tr("free", "wolna"); got != "free" {
		t.Errorf("english = %q", got)
	}
	setLanguage("pl")
	defer setLanguage("en")
	if got := tr("free", "wolna"); got != "wolna" {
		t.Errorf("polish = %q", got)
	}
	setLanguage("de")
	if got := tr("free", "wolna"); got != "free" {
		t.Errorf("other language should fall back to english, got %q", got)
	}
}
