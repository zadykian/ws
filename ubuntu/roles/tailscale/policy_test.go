package tailscale

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/slot"
	"github.com/zadykian/ws/internal/tailnet"
)

// trailingComma matches a comma that only a closing bracket follows.
var trailingComma = regexp.MustCompile(`,(\s*[}\]])`)

// stripHuJSON turns HuJSON into JSON: it drops the comments that sit outside a string, then the
// commas that only a closing bracket follows.
func stripHuJSON(src string) string {
	var out strings.Builder
	inString := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch {
		case inString:
			out.WriteByte(c)
			if c == '\\' && i+1 < len(src) {
				i++
				out.WriteByte(src[i])
			} else if c == '"' {
				inString = false
			}
		case c == '"':
			inString = true
			out.WriteByte(c)
		case strings.HasPrefix(src[i:], "//"):
			for i < len(src) && src[i] != '\n' {
				i++
			}
			out.WriteByte('\n')
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return out.String()
			}
			i += end + 3
		default:
			out.WriteByte(c)
		}
	}
	return trailingComma.ReplaceAllString(out.String(), "$1")
}

type grant struct {
	Src []string `json:"src"`
	Dst []string `json:"dst"`
	IP  []string `json:"ip"`
}

type policy struct {
	TagOwners     map[string][]string `json:"tagOwners"`
	ACLs          []json.RawMessage   `json:"acls"`
	Grants        []grant             `json:"grants"`
	AutoApprovers struct {
		Routes   map[string][]string `json:"routes"`
		ExitNode []string            `json:"exitNode"`
	} `json:"autoApprovers"`
	NodeAttrs []struct {
		Target []string `json:"target"`
		Attr   []string `json:"attr"`
	} `json:"nodeAttrs"`
	SSH json.RawMessage `json:"ssh"`
}

func loadPolicy(t *testing.T) (policy, string) {
	raw, err := os.ReadFile("policy.hujson")
	if err != nil {
		t.Fatal(err)
	}
	var p policy
	dec := json.NewDecoder(strings.NewReader(stripHuJSON(string(raw))))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		t.Fatalf("policy.hujson: %v", err)
	}
	return p, string(raw)
}

func TestStripHuJSONKeepsStrings(t *testing.T) {
	t.Parallel()
	got := stripHuJSON("// a\n{\"u\": \"http://x/*y*/\", /* c */ \"l\": [1, 2,],}")
	var v struct {
		U string `json:"u"`
		L []int  `json:"l"`
	}
	if err := json.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("%q: %v", got, err)
	}
	if v.U != "http://x/*y*/" || !slices.Equal(v.L, []int{1, 2}) {
		t.Errorf("got %+v from %q", v, got)
	}
}

func TestPolicyAdminOwnsTheTag(t *testing.T) {
	t.Parallel()
	p, _ := loadPolicy(t)
	if len(p.TagOwners) != 1 || !slices.Equal(p.TagOwners[tailnet.HostTag], []string{"autogroup:admin"}) {
		t.Errorf("tagOwners = %v, want %s owned by autogroup:admin alone", p.TagOwners, tailnet.HostTag)
	}
}

// The one grant reaches every node and every route that the console approved. Those are the hosts,
// their slots and the VPN's floors that a host relays, whose ranges never enter the file. It
// reaches the internet through an exit node too.
func TestPolicyOneGrantMembersToEveryRoute(t *testing.T) {
	t.Parallel()
	p, _ := loadPolicy(t)
	want := grant{Src: []string{"autogroup:member"}, Dst: []string{"*", "autogroup:internet"}, IP: []string{"*"}}
	if len(p.Grants) != 1 || !slices.Equal(p.Grants[0].Src, want.Src) ||
		!slices.Equal(p.Grants[0].Dst, want.Dst) || !slices.Equal(p.Grants[0].IP, want.IP) {
		t.Errorf("grants = %+v, want the one grant %+v", p.Grants, want)
	}
}

// A host reaches nothing. No rule names a tag as its source. The acls are empty, so the allow-all
// default of a policy with no acls does not apply.
func TestPolicyAHostReachesNothing(t *testing.T) {
	t.Parallel()
	p, _ := loadPolicy(t)
	if p.ACLs == nil || len(p.ACLs) != 0 {
		t.Errorf("acls = %v, want an empty list", p.ACLs)
	}
	for _, g := range p.Grants {
		for _, s := range g.Src {
			if strings.HasPrefix(s, "tag:") || s == "*" || s == "autogroup:tagged" {
				t.Errorf("grant source %q lets a host start a connection", s)
			}
		}
	}
	if p.SSH != nil {
		t.Error("the policy holds an ssh section: ws's hosts run sshd")
	}
}

func TestPolicyHostsCacheTheirNetworkMap(t *testing.T) {
	t.Parallel()
	p, _ := loadPolicy(t)
	if len(p.NodeAttrs) != 1 || !slices.Equal(p.NodeAttrs[0].Target, []string{tailnet.HostTag}) ||
		!slices.Equal(p.NodeAttrs[0].Attr, []string{"cache-network-maps"}) {
		t.Errorf("nodeAttrs = %+v, want cache-network-maps on %s", p.NodeAttrs, tailnet.HostTag)
	}
}

func TestPolicyNamesNoAccount(t *testing.T) {
	t.Parallel()
	_, raw := loadPolicy(t)
	if strings.Contains(raw, "@") {
		t.Error("policy.hujson holds an account: the file is public")
	}
}

// A host advertises its slot and its exit node, and the policy approves both with no click, for
// that range alone. No host may advertise another range.
func TestPolicyApprovesTheSlotRangeAndTheExitNodeForHostsAlone(t *testing.T) {
	t.Parallel()
	p, _ := loadPolicy(t)
	if len(p.AutoApprovers.Routes) != 1 || !slices.Equal(p.AutoApprovers.Routes[slot.Range.String()], []string{tailnet.HostTag}) {
		t.Errorf("autoApprovers.routes = %v, want %s approved for %s alone", p.AutoApprovers.Routes, slot.Range.String(), tailnet.HostTag)
	}
	if !slices.Equal(p.AutoApprovers.ExitNode, []string{tailnet.HostTag}) {
		t.Errorf("autoApprovers.exitNode = %v, want %s alone", p.AutoApprovers.ExitNode, tailnet.HostTag)
	}
}
