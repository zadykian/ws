package ikeward

import (
	"path"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/resource/file"
	"github.com/zadykian/ws/internal/ikewardinstall"
	"github.com/zadykian/ws/ubuntu/values"
)

// Values is values.VPNFile from the VPN's plain inputs, by lookup, in the run of the secrets task,
// which sets each. Empty inputs remove it, and a run without the task keeps it. host is the host's
// own file, whose networks no floor may overlap. The file shows no diff, as the secrets give it.
func Values(m effect.Machine, host values.Host, lookup func(string) (string, bool)) ([]resource.Resource, error) {
	dns, dnsSet := lookup(ikewardinstall.DNSVar)
	domains, domainsSet := lookup(ikewardinstall.DomainsVar)
	floors, floorsSet := lookup(ikewardinstall.FloorsVar)
	if !dnsSet && !domainsSet && !floorsSet {
		return nil, nil
	}
	v := values.VPN{DNS: strings.TrimSpace(dns), Domains: strings.Fields(domains), Floors: strings.Fields(floors)}
	if v.Empty() {
		return []resource.Resource{file.Absent{M: m, Path: values.VPNFile}}, nil
	}
	if err := v.Check(host); err != nil {
		return nil, err
	}
	text, err := yaml.Marshal(v)
	if err != nil {
		return nil, err
	}
	content := append([]byte(file.Header("#")+"\n"), text...)
	return []resource.Resource{
		file.Dir{M: m, Path: path.Dir(values.VPNFile), Mode: 0o755, CreateOnly: true},
		file.File{M: m, Path: values.VPNFile, Mode: 0o600, Content: content, Secret: true},
	}, nil
}
