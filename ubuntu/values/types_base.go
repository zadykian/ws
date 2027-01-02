package values

// Base is roles/base's keys.
type Base struct {
	// Locale is the system locale, as en_US.UTF-8.
	Locale string `yaml:"WS_LOCALE"`
	// Swappiness is vm.swappiness.
	Swappiness int `yaml:"WS_SWAPPINESS"`
	// NightlyUpgrades turns on the timer of the night's upgrades. The host writes its own into each
	// guest's copy, so that one key turns a host and its guests off, as for a job of CI.
	NightlyUpgrades bool `yaml:"WS_NIGHTLY_UPGRADES_ENABLED"`
}

// Claude is roles/claude's keys.
type Claude struct {
	// TelemetryEnv is the environment that sends claude's telemetry to the collector.
	TelemetryEnv map[string]string `yaml:"WS_CLAUDE_TELEMETRY_ENV"`
	// Marketplaces are those that claude fetches beside the toolkit's.
	Marketplaces Marketplaces `yaml:"WS_CLAUDE_MARKETPLACES"`
}

// Docker is roles/docker's keys: its networks, which a machine moves clear of a LAN or a VPN.
type Docker struct {
	BridgeIP           string `yaml:"WS_DOCKER_BRIDGE_IP"`
	BridgePrefixLength int    `yaml:"WS_DOCKER_BRIDGE_PREFIX_LENGTH"`
	AddressPool        string `yaml:"WS_DOCKER_ADDRESS_POOL"`
}
