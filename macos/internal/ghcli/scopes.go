package ghcli

import "strings"

// Scopes are what ws asks of gh's login beyond gh's own repo, read:org and gist. A push that
// changes a workflow needs workflow. Setup adds a card's signing key and servers remove deletes a
// guest's by admin:ssh_signing_key, which holds the write and read of the signing keys.
var Scopes = []string{"workflow", "admin:ssh_signing_key"}

// Refresh is the command that gives gh's login the scopes it lacks, and keeps those it holds.
var Refresh = "gh auth refresh -s " + strings.Join(Scopes, ",")
