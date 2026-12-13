package ghcli

import "strings"

// Scopes are what ws asks of gh's login beyond gh's own repo, read:org and gist. A push that
// changes a workflow needs workflow. Setup replaces a changed key and servers remove deletes a
// guest's by the admin scopes of both kinds of keys, which hold their write and read.
var Scopes = []string{"workflow", "admin:public_key", "admin:ssh_signing_key"}

// Refresh is the command that gives gh's login the scopes it lacks, and keeps those it holds.
var Refresh = "gh auth refresh -s " + strings.Join(Scopes, ",")
