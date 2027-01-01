package secrets

// The functions that HostKeys and Init alone call, for the tests of their own rules.
var (
	AddDeployKey    = addDeployKey
	DeleteDeployKey = deleteDeployKey
	DeployKeys      = deployKeys
	FnoxEnv         = fnoxEnv
	HasSecrets      = hasSecrets
	NewFleet        = newFleet
	PlanDeployKeys  = planDeployKeys
	SetHostKey      = setHostKey
)
