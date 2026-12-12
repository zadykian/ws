package values

// Git is the git role's keys.
type Git struct {
	// Clones are the repositories cloned once each.
	Clones []GitClone `yaml:"WS_GIT_CLONES"`
}

// GitClone is a repository, without a token, and where ws clones it.
type GitClone struct {
	Repo string `yaml:"repo,omitempty"`
	Dest string `yaml:"dest,omitempty"`
}

// Signoz is the signoz role's keys.
type Signoz struct {
	URL           string `yaml:"WS_SIGNOZ_URL"`
	RetentionDays int    `yaml:"WS_SIGNOZ_RETENTION_DAYS"`
	// StorageCapGiB and StorageCapDiskPercent bound the telemetry's size at the smaller of the two:
	// GiB, and a whole percent of the root's filesystem. Unset (0), the percent gives way to an
	// eighth of the drive that holds root, or to 25% where WS_INCUS_POOL_SOURCE is set.
	StorageCapGiB         int      `yaml:"WS_SIGNOZ_STORAGE_CAP_GIB"`
	StorageCapDiskPercent int      `yaml:"WS_SIGNOZ_STORAGE_CAP_DISK_PERCENT"`
	Dashboards            []string `yaml:"WS_SIGNOZ_DASHBOARDS"`
}
