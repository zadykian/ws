package values

// The collector's way to SigNoz's intake, which SigNoz publishes on the host's loopback.
const (
	// SignozIntake is SigNoz's OTLP/gRPC intake on the host's loopback. It stays open to any local
	// process there: Docker publishes a port and no socket.
	SignozIntake = "127.0.0.1:14317"
	// GuestsIntake is the host's collector's OTLP/gRPC receiver of its guests, on its loopback, which
	// each guest's device connects to. Their data passes the collector on its way to SigNoz.
	GuestsIntake = "127.0.0.1:4319"
	// OTLPSocket is where a guest's collector reaches the host's collector, in a directory that the
	// image holds: the proxy device makes none (ubuntu/roles/incus/sockets.md).
	OTLPSocket = "/var/lib/ws/otlp/signoz.sock"
	// OtelcolID is the user ID and the group ID of otelcol-contrib in every guest. A guest's device
	// names them by number for the socket's owner, so ws makes the account before the .deb does.
	OtelcolID = 800
)

// The guest's ends of the host's agent and git proxy, beside OTLPSocket and outside /run, which a
// guest mounts over what Incus binds there. The image holds their directories too.
const (
	// SSHAgentSocket is where a guest's ssh reaches the host's agent of its keys.
	SSHAgentSocket = "/var/lib/ws/ssh-agent/agent.sock"
	// GitProxyGHSocket is where a guest's gh reaches the host's git proxy to GitHub.
	GitProxyGHSocket = "/var/lib/ws/git-proxy/gh.sock"
	// GitProxyGitAddress is where a guest's git reaches the git proxy, on the guest's loopback, as git
	// takes no socket. The git proxy routes a call by this Host and the path's first part.
	GitProxyGitAddress = "127.0.0.1:14380"
)

// SSHAgentKeyDir is where a host keeps the keys that its agents serve: guests/GUEST/sign for each
// guest and host/deploy for its own. Each is in the TPM or sealed by the host's key.
const SSHAgentKeyDir = "/var/lib/ws/keys"

// OTLPEndpoint is a guest's exporter endpoint of the collector's config: the socket that its
// device makes to the host's collector.
func (Values) OTLPEndpoint() string { return "unix://" + OTLPSocket }

// OTLPEndpoint is the host's exporter endpoint: its own SigNoz, on loopback.
func (Host) OTLPEndpoint() string { return SignozIntake }

// Sensors reports whether the collector scrapes node_exporter for temperatures and fans: a guest's
// sysfs shows the host's, so a guest would send them under its own name.
func (Values) Sensors() bool { return false }

// Sensors is true on the host, which has the board's sensors.
func (Host) Sensors() bool { return true }

// ReceivesGuests reports whether the collector takes the guests' data, on GuestsIntake: a guest has
// none.
func (Values) ReceivesGuests() bool { return false }

// ReceivesGuests is true on the host, whose guests' devices connect to its collector.
func (Host) ReceivesGuests() bool { return true }
