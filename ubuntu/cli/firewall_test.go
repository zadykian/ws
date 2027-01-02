package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// firewallFile holds mise's firewall, which only the host sets up.
const firewallFile = rolesDir + "/security/mise.host.toml"

// sshRule is mise's rule that lets SSH in, whole. Once ufw denies what comes in, the maintainer's
// login hangs on it: a source, another port, protocol or action would lock them out.
var sshRule = map[string]any{
	"name": "ssh", "direction": "incoming", "action": "allow", "protocol": "tcp", "port": int64(22),
}

// firewallRules is the key of the firewall's rules, which mise merges by name.
const firewallRules = "rules"

// readFirewall returns the table of the mise file at path that sets up ufw, each key that it holds,
// and its rules.
func readFirewall(t *testing.T, path string) (table map[string]any, rules []map[string]any) {
	text, err := os.ReadFile(path) //nolint:gosec // a file of the tree, found by the test
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Bootstrap struct {
			Linux struct {
				Firewall map[string]any `toml:"firewall"`
			} `toml:"linux"`
		} `toml:"bootstrap"`
	}
	if err := toml.Unmarshal(text, &c); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	table = c.Bootstrap.Linux.Firewall
	if list, ok := table[firewallRules].([]any); ok {
		for _, r := range list {
			rule, ok := r.(map[string]any)
			if !ok {
				t.Fatalf("%s: the rule %v is no table", path, r)
			}
			rules = append(rules, rule)
		}
	} else if table[firewallRules] != nil {
		t.Fatalf("%s: the firewall's rules are %v, no list", path, table[firewallRules])
	}
	return table, rules
}

// TestFirewallLetsSSHIn holds ufw, incoming denied, outgoing allowed, and the rule ssh as sshRule
// gives it. Only the job metal logs in over SSH, and after the merge, so this test is a pull
// request's guard.
func TestFirewallLetsSSHIn(t *testing.T) {
	t.Parallel()
	fw, rules := readFirewall(t, firewallFile)
	if fw["backend"] != "ufw" || fw["default_incoming"] != "deny" || fw["default_outgoing"] != "allow" {
		t.Errorf("the firewall is %v, incoming %v, outgoing %v; want ufw, deny, allow",
			fw["backend"], fw["default_incoming"], fw["default_outgoing"])
	}
	var ssh []map[string]any
	for _, r := range rules {
		if r["name"] == sshRule["name"] {
			ssh = append(ssh, r)
		}
	}
	if len(ssh) != 1 || !reflect.DeepEqual(ssh[0], sshRule) {
		t.Errorf("the rules named ssh are %v; want %v alone", ssh, sshRule)
	}
}

// TestFirewallSSHRuleIsSecuritysAlone fails where another role's mise file names the rule ssh, or
// a rule on port 22. As mise merges rules by name, such a rule could replace or undo sshRule. It
// fails on each key but the rules too: exclusive, for one, would reset the rules that ufw holds.
func TestFirewallSSHRuleIsSecuritysAlone(t *testing.T) {
	t.Parallel()
	for _, name := range roleFiles {
		files, err := filepath.Glob(filepath.Join(rolesDir, "*", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f == filepath.Clean(firewallFile) {
				continue
			}
			fw, rules := readFirewall(t, f)
			for key, value := range fw {
				if key != firewallRules {
					t.Errorf("%s: the firewall's %s = %v; each key but the rules is security's alone", f, key, value)
				}
			}
			for _, r := range rules {
				if r["name"] == sshRule["name"] || r["port"] == sshRule["port"] {
					t.Errorf("%s: rule %v; the rule on port 22 is security's alone", f, r)
				}
			}
		}
	}
}
