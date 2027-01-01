package values

// SignozIntake is SigNoz's OTLP/gRPC intake on the host's loopback. It stays open to any local
// process there: Docker publishes a port and no socket.
const SignozIntake = "127.0.0.1:14317"

// SSHAgentKeyDir holds the keys that a host's agents serve, each in the TPM or sealed by the host's
// key.
const SSHAgentKeyDir = "/var/lib/ws/keys"

// OTLPEndpoint is where the host's collector sends, SigNoz on its loopback. A guest runs no
// collector.
func (Host) OTLPEndpoint() string { return SignozIntake }
