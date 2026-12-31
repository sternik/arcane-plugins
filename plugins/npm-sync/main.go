package main

import (
	"context"
	"log"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"getarcane.dev/types/v3/plugin"
)

var (
	last        atomic.Pointer[status]
	requests    = make(chan chan struct{})
	overridesMu sync.Mutex
)

func main() {
	plugin.Register(plugin.Plugin{
		ID:      "npm-sync",
		Name:    "Nginx Proxy Manager sync",
		Version: "0.7.2",
		Author:  "sternik",
		Description: "Manage Nginx Proxy Manager (Proxy Manager) proxy hosts from Arcane containers. " +
			"Refresh (sync) only reads containers and the Proxy Manager. Saving an edit creates or updates " +
			"the proxy host in the Proxy Manager, and Delete removes it.\n\n" +
			"Allow background access with containers:list, then set the Proxy Manager API URL, email, " +
			"password and base domain on the plugin's page. The host address can stay empty: the plugin " +
			"picks the most common forward host from the existing proxy hosts. Docker network is only " +
			"needed in container mode.\n\n" +
			"Refresh checks every running container: which subdomain it would get, which IP and port it " +
			"would forward to, and whether the Proxy Manager already has a matching proxy host. Each row " +
			"can be edited: change the hostname, add aliases, choose the container port, pick the scheme, " +
			"or skip the container. Availability of hostname and aliases is checked live. Overrides are " +
			"stored by container name.\n\n" +
			"A subdomain comes from the compose project name when the container is auto-named <project>-..., " +
			"otherwise from the service or container name. In a compose project with several web containers " +
			"only the primary service is suggested; other services stay hidden as secondary until edited " +
			"or enabled with a label. Proxy Manager hosts are matched by domain or by the same forward " +
			"scheme, host and port, and an ambiguous port or scheme is resolved from an existing proxy host " +
			"when possible.\n\n" +
			"Override the name with labels arcane.proxy.host (subdomain or full domain) or " +
			"arcane.proxy.domain (full domain), choose the container port with arcane.proxy.port, " +
			"choose the scheme with arcane.proxy.scheme, and set arcane.proxy.enable=false to skip a container.",
		Permissions: []string{"containers:list"},
		RBAC:        plugin.RBAC{Permissions: []string{"status", "save", "secret", "override", "apply", "delete"}},
		Frontend:    plugin.Frontend{Entry: "dist/index.html"},
		Commands: map[string]plugin.Handler{
			"status":   showStatus,
			"sync":     syncNow,
			"save":     save,
			"secret":   readSecret,
			"networks": listNetworks,
			"override": setOverride,
			"apply":    applyOverride,
			"delete":   deleteContainerHost,
			"check":    checkDomains,
		},
		Run:   run,
		Hooks: plugin.Hooks{UI: map[string]string{"sidebar": "Proxy Manager"}},
	})
}

// run is the only place that reads containers and the Proxy Manager for the
// preview. Background permissions let it see the same containers regardless of
// who triggered the refresh.
func run(ctx plugin.Context) error {
	next := time.NewTimer(5 * time.Second) // Arcane registers the plugin after starting it.
	defer next.Stop()
	for {
		var done chan struct{}
		select {
		case <-ctx.Done():
			return nil
		case <-next.C:
		case done = <-requests:
		}
		limited, cancel := context.WithTimeout(ctx, 50*time.Second)
		preview(ctx.WithContext(limited))
		cancel()
		if done != nil {
			close(done)
		}
		next.Reset(time.Minute)
	}
}

// syncNow asks the worker to refresh the preview and waits until it is done.
func syncNow(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	return requestSync(ctx)
}

func requestSync(ctx plugin.Context) error {
	done := make(chan struct{})
	select {
	case requests <- done:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func showStatus(ctx plugin.Context) error {
	if lang, ok := ctx.Params["lang"].(string); ok && strings.TrimSpace(lang) != "" {
		setLanguage(lang)
		if current := last.Load(); current != nil && current.lang != language() {
			_ = requestSync(ctx)
		}
	}
	raw, err := rawSettings(ctx)
	if err != nil {
		return err
	}
	if len(raw) > 0 {
		ctx.Result["settings"] = viewSettings(raw)
	}
	if current := last.Load(); current != nil {
		ctx.Result["sync"] = current
	}
	return nil
}

// save stores settings that take priority over plugins.yaml. An empty secret
// keeps the current one. Changed credentials are verified against the Proxy
// Manager before saving, so a typo does not replace working settings.
func save(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	merged, err := rawSettings(ctx)
	if err != nil {
		return err
	}
	previous := maps.Clone(merged)
	changes := maps.Collect(maps.All(ctx.Params))
	delete(changes, "lang")
	if secret, _ := changes["secret"].(string); strings.TrimSpace(secret) == "" {
		if existing, ok := merged["secret"]; ok {
			changes["secret"] = existing
		} else {
			delete(changes, "secret")
		}
	}
	maps.Copy(merged, changes)
	cfg, parseErr := parseSettings(merged)
	if parseErr != nil {
		return parseErr
	}
	if _, previousErr := parseSettings(previous); previousErr != nil || credentialsChanged(previous, merged) {
		if _, checkErr := listProxyHosts(ctx, cfg); checkErr != nil {
			return checkErr
		}
	}
	_, err = ctx.Call(plugin.Request{
		Operation: "storage.set",
		Path:      map[string]string{"key": "settings"},
		Body:      changes,
	})
	if err == nil {
		last.Store(nil)
	}
	return err
}

// readSecret lets the page copy the password to environments that have none.
// It needs its own permission.
func readSecret(ctx plugin.Context) error {
	raw, err := rawSettings(ctx)
	if err != nil {
		return err
	}
	ctx.Result["secret"] = raw["secret"]
	return nil
}

// listNetworks returns the networks of the running containers, for the choice
// in the settings.
func listNetworks(ctx plugin.Context) error {
	setLanguageParam(ctx.Params)
	containers, err := running(ctx)
	if err != nil {
		return err
	}
	names := make(map[string]bool)
	for _, c := range containers {
		for name := range c.NetworkSettings.Networks {
			names[name] = true
		}
	}
	ctx.Result["networks"] = slices.Sorted(maps.Keys(names))
	return nil
}

// preview refreshes the read-only report stored in last.
func preview(ctx plugin.Context) {
	current := &status{Synced: time.Now(), lang: language()}
	raw, err := rawSettings(ctx)
	if err != nil {
		current.Problem = err.Error()
		storeStatus(current)
		return
	}
	if len(raw) == 0 {
		last.Store(nil)
		return
	}
	cfg, err := parseSettings(raw)
	if err != nil {
		current.Problem = err.Error()
		view := viewSettings(raw)
		current.URL, current.Zone, current.Mode = view.URL, view.Zone, view.Mode
		storeStatus(current)
		return
	}
	current.URL, current.Zone, current.Mode = cfg.URL, cfg.Zone, cfg.Mode

	containers, err := running(ctx)
	if err != nil {
		current.Problem = err.Error()
		storeStatus(current)
		return
	}
	hosts, err := listProxyHosts(ctx, cfg)
	if err != nil {
		current.Problem = "Proxy Manager: " + err.Error()
		storeStatus(current)
		return
	}
	overrides, err := loadOverrides(ctx)
	if err != nil {
		current.Problem = err.Error()
		storeStatus(current)
		return
	}
	if cfg.Mode == "host" && strings.TrimSpace(cfg.HostAddress) == "" {
		cfg.HostAddress = inferHostAddress(hosts)
		if cfg.HostAddress == "" {
			current.Problem = tr("cannot detect the host address from the proxy hosts; set it in the settings", "nie udało się wykryć adresu hosta z istniejących hostów proxy; ustaw go w ustawieniach")
			storeStatus(current)
			return
		}
	}
	current.HostAddress = cfg.HostAddress
	current.NpmHosts = len(hosts)
	current.hosts = hosts
	current.Containers = visibleRows(previewRows(cfg, containers, hosts, overrides))
	storeStatus(current)
}

func storeStatus(current *status) {
	previous := last.Swap(current)
	if current.Problem != "" && (previous == nil || previous.Problem != current.Problem) {
		log.Print(current.Problem)
	}
}
