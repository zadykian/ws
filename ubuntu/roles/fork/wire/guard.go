package wire

// Repo is a repository of a fork that holds work past what its birth gave it. Its commits are those
// that no remote holds and its birth did not, and its paths the first few changed since the birth.
type Repo struct {
	Path    string   `json:"path"`
	Commits int      `json:"commits,omitempty"`
	Changed []string `json:"changed,omitempty"`
}
