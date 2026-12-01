package values

import "github.com/zadykian/ws/ubuntu/handles"

// SignozIntake is SigNoz's OTLP/gRPC intake on the host's loopback. It stays open to any local
// process there: Docker publishes a port and no socket.
const SignozIntake = "127.0.0.1:14317"

// SSHAgentKeyDir is where a host keeps the keys that its agents serve: guests/GUEST/sign for each
// guest and host/deploy for its own. Each is in the TPM or sealed by the host's key.
const SSHAgentKeyDir = "/var/lib/ws/keys"

// OTLPEndpoint is a guest's exporter endpoint of the collector's config: the socket that its
// device makes to the host's collector.
func (Values) OTLPEndpoint() string { return "unix://" + handles.OTLP.Socket }

// OTLPEndpoint is the host's exporter endpoint: its own SigNoz, on loopback.
func (Host) OTLPEndpoint() string { return SignozIntake }

// Sensors reports whether the collector scrapes node_exporter for temperatures and fans: a guest's
// sysfs shows the host's, so a guest would send them under its own name.
func (Values) Sensors() bool { return false }

// Sensors is true on the host, which has the board's sensors.
func (Host) Sensors() bool { return true }

// ReceivesGuests reports whether the collector takes the guests' data, on handles.GuestsIntake: a
// guest has none.
func (Values) ReceivesGuests() bool { return false }

// ReceivesGuests is true on the host, whose guests' devices connect to its collector.
func (Host) ReceivesGuests() bool { return true }
