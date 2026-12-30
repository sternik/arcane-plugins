package main

import "time"

type (
	settings struct {
		URL         string `json:"url"`
		Identity    string `json:"identity"`
		Secret      string `json:"secret"`
		Zone        string `json:"zone"`
		Mode        string `json:"mode"`
		HostAddress string `json:"hostAddress"`
		Network     string `json:"network"`
		Scheme      string `json:"scheme"`
	}

	settingsView struct {
		URL         string `json:"url"`
		Identity    string `json:"identity"`
		Zone        string `json:"zone"`
		Mode        string `json:"mode"`
		HostAddress string `json:"hostAddress"`
		Network     string `json:"network"`
		Scheme      string `json:"scheme"`
		HasSecret   bool   `json:"hasSecret"`
	}

	container struct {
		Labels          map[string]string `json:"labels"`
		NetworkSettings struct {
			Networks map[string]struct {
				IPv4 string `json:"ipAddress"`
				IPv6 string `json:"globalIPv6Address"`
			} `json:"networks"`
		} `json:"networkSettings"`
		HostConfig struct {
			NetworkMode string `json:"networkMode"`
		} `json:"hostConfig"`
		Ports []containerPort `json:"ports"`
		ID    string          `json:"id"`
		Image string          `json:"image"`
		State string          `json:"state"`
		Names []string        `json:"names"`
	}

	containerPort struct {
		IP          string `json:"ip"`
		Type        string `json:"type"`
		PrivatePort int    `json:"privatePort"`
		PublicPort  int    `json:"publicPort"`
	}

	row struct {
		Container     string       `json:"container"`
		Project       string       `json:"project,omitempty"`
		Image         string       `json:"image"`
		Domain        string       `json:"domain"`
		Aliases       []string     `json:"aliases,omitempty"`
		Override      *override    `json:"override,omitempty"`
		State         string       `json:"state"`
		Detail        string       `json:"detail"`
		Scheme        string       `json:"scheme"`
		ContainerIP   string       `json:"containerIp,omitempty"`
		Network       string       `json:"network,omitempty"`
		ContainerPort int          `json:"containerPort,omitempty"`
		PublishedPort int          `json:"publishedPort,omitempty"`
		TargetHost    string       `json:"targetHost,omitempty"`
		TargetPort    int          `json:"targetPort,omitempty"`
		PortOptions   []portOption `json:"portOptions,omitempty"`
		NpmHostID     int          `json:"npmHostId,omitempty"`
		NpmTarget     string       `json:"npmTarget,omitempty"`
		NpmDomains    []string     `json:"npmDomains,omitempty"`
	}

	status struct {
		Synced      time.Time   `json:"synced"`
		URL         string      `json:"url"`
		Zone        string      `json:"zone"`
		Mode        string      `json:"mode"`
		HostAddress string      `json:"hostAddress,omitempty"`
		Problem     string      `json:"problem"`
		NpmHosts    int         `json:"npmHosts"`
		Containers  []row       `json:"containers"`
		hosts       []proxyHost `json:"-"`
		lang        string      `json:"-"`
	}

	domainCheck struct {
		Input     string `json:"input"`
		Domain    string `json:"domain,omitempty"`
		Reason    string `json:"reason,omitempty"`
		NpmTarget string `json:"npmTarget,omitempty"`
		Container string `json:"container,omitempty"`
		NpmHostID int    `json:"npmHostId,omitempty"`
		Available bool   `json:"available"`
	}

	// override is a manual edit for one container, stored by the plugin.
	override struct {
		Host     string   `json:"host,omitempty"`
		Aliases  []string `json:"aliases,omitempty"`
		Scheme   string   `json:"scheme,omitempty"`
		Port     int      `json:"port,omitempty"`
		Disabled bool     `json:"disabled,omitempty"`
	}

	portOption struct {
		ContainerPort int `json:"containerPort"`
		PublishedPort int `json:"publishedPort,omitempty"`
	}

	portError struct {
		state  string
		detail string
	}

	proxyHost struct {
		DomainNames           []string       `json:"domain_names"`
		ForwardScheme         string         `json:"forward_scheme"`
		ForwardHost           string         `json:"forward_host"`
		AdvancedConfig        string         `json:"advanced_config"`
		Meta                  map[string]any `json:"meta,omitempty"`
		Locations             []any          `json:"locations,omitempty"`
		ID                    int            `json:"id"`
		ForwardPort           int            `json:"forward_port"`
		AccessListID          int            `json:"access_list_id"`
		CertificateID         int            `json:"certificate_id"`
		SSLForced             bool           `json:"ssl_forced"`
		CachingEnabled        bool           `json:"caching_enabled"`
		BlockExploits         bool           `json:"block_exploits"`
		AllowWebsocketUpgrade bool           `json:"allow_websocket_upgrade"`
		HTTP2Support          bool           `json:"http2_support"`
		Enabled               bool           `json:"enabled"`
		HSTSEnabled           bool           `json:"hsts_enabled"`
		HSTSSubdomains        bool           `json:"hsts_subdomains"`
		TrustForwardedProto   bool           `json:"trust_forwarded_proto"`
	}

	hostDefaults struct {
		CertificateID         int
		AccessListID          int
		SSLForced             bool
		CachingEnabled        bool
		BlockExploits         bool
		AllowWebsocketUpgrade bool
		HTTP2Support          bool
		HSTSEnabled           bool
		HSTSSubdomains        bool
		TrustForwardedProto   bool
	}
)

const (
	statePending        = "pending"
	stateExists         = "exists"
	stateDiffers        = "differs"
	stateDuplicate      = "duplicate"
	stateInvalid        = "invalid"
	stateNoIP           = "no-ip"
	stateNoPort         = "no-port"
	stateAmbiguousPort  = "ambiguous-port"
	stateNotPublished   = "not-published"
	stateDisabled       = "disabled"
	stateSecondary      = "secondary"
	stateExternal       = "external"
	labelPrefix         = "arcane.proxy."
	labelEnable         = labelPrefix + "enable"
	labelHost           = labelPrefix + "host"
	labelDomain         = labelPrefix + "domain"
	labelPort           = labelPrefix + "port"
	labelScheme         = labelPrefix + "scheme"
	composeProjectLabel = "com.docker.compose.project"
	composeServiceLabel = "com.docker.compose.service"
)
