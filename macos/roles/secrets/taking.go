package secrets

// Taking is what Deploy does to the deploy keys, which Confirm shows before any of them changes. A
// host answers ssh's hostname with any name it likes, so Deploy may take another host's title. A
// rebuilt host's enroll and a renamed host's rightly do so.
type Taking struct {
	// Label is the hostname, which titles the deploy key.
	Label string
	// DeployKey is the host agent's deploy key.
	DeployKey string
	// DeployKeys are the deploy keys that go and that are not the host's own under its title:
	// another key titled Label, or the host's key under another title.
	DeployKeys []DeployKey
}
