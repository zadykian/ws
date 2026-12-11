package wire

// The exit codes of a fail, as sysexits.h gives them, but ExitGuarded and ExitRunning, which are
// the service's own. The client and the help name them here, so that no side holds a copy.
const (
	// ExitGuarded is the exit code of a removal that the guard or the fork's own forks refuse, which
	// a flag overrides.
	ExitGuarded = 3
	// ExitUsage is the exit code of a request that does not read.
	ExitUsage = 64
	// ExitNoInput is the exit code of a name that the caller may not reach.
	ExitNoInput = 66
	// ExitUnavailable is the exit code of a review that the host takes none of: no guest takes
	// WS_REVIEW, or the host holds no claude token.
	ExitUnavailable = 69
	// ExitSoftware is the exit code of a fault in the service or its operation.
	ExitSoftware = 70
	// ExitTempFail is the exit code of a create or a start that a limit refuses for now.
	ExitTempFail = 75
	// ExitNoPerm is the exit code of a request that the caller may not make.
	ExitNoPerm = 77
)

// CodeNotFound is the fail's code for a name that the caller may not reach.
const CodeNotFound = "not-found"
