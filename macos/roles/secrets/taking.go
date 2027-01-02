package secrets

// Taking is what Deploy does to the deploy keys, which Confirm shows before any of them changes. A
// rebuilt host's enroll takes the older key of its name. A renamed host's takes its own key under
// the older title.
type Taking struct {
	// DeployKey is the host's deploy key.
	DeployKey string
	// DeployKeys are the deploy keys that go and that are not the host's own under its title. Each is
	// another key under that title, or the host's key under another title.
	DeployKeys []DeployKey
}
