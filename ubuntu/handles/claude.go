package handles

// The volume that a guest and every fork of its tree mount, for claude's transcripts, memory and
// login. The incus role makes it, the claude role links into it, and the fork service gives it to
// each fork.
const (
	// ClaudeDevice is the instance's device that mounts the guest's volume of claude's files.
	ClaudeDevice = "claude"
	// ClaudeDir is where the instance mounts that volume.
	ClaudeDir = "/var/lib/ws/claude"
)

// ReviewToken is the host's sealed credential of the claude token that the reviewer's rounds run
// by. The secrets role seals it, and the fork service decrypts it at each round.
const ReviewToken = "ws-review-claude-token"

// ClaudeVolume is the name of the volume that holds claude's files of the listed guest name.
func ClaudeVolume(guest string) string { return guest + "-claude" }
