package secrets

// The functions that HostKeys and Init alone call, for the tests of their own rules.
var (
	AddDeployKey    = addDeployKey
	DeleteDeployKey = deleteDeployKey
	DeployKeys      = deployKeys
	FnoxEnv         = fnoxEnv
	NewFleet        = newFleet
	ParseConfig     = parseConfig
	PlanDeployKeys  = planDeployKeys
)
