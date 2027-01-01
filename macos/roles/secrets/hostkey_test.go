package secrets_test

import "github.com/zadykian/ws/macos/roles/secrets"

// newerKey is a host key of ws-a once it is rebuilt.
const newerKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHostC"

// profileWrote is ws-a's profile file as fnox leaves it once fnox -P ws-a set has added a value.
const profileWrote = `# ws-a's own values.
[providers.host]
type = "age"

[providers.host.recipients]
nano = "` + recipientB + `"
backup = "` + backupKey + `"
ws-a = "` + hostRecipient + `"

[secrets]
WS_VPN_PASSWORD= { provider = "host", value = "fnox-age-batch-v1:YWdl" }
`

// repository is a clone's files once ws-a is added.
func repository() secrets.Files {
	return secrets.Files{secrets.SharedFile: []byte(fnoxWrote), "fnox.ws-a.toml": []byte(profileWrote)}
}
