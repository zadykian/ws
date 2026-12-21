package secrets

// The functions that HostKeys and Init alone call, for the tests of their own rules.
var (
	AddDeployKey    = addDeployKey
	DeleteDeployKey = deleteDeployKey
	DeployKeys      = deployKeys
	FnoxEnv         = fnoxEnv
	HasSecrets      = hasSecrets
	KnownKeys       = knownKeys
	NewFleet        = newFleet
	PlanDeployKeys  = planDeployKeys
	SetHostKey      = setHostKey
	Strays          = strays
)

// Stray is stray, for the same tests.
type Stray = stray
