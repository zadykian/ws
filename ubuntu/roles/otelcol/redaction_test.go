package otelcol_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/values"
)

const redaction = "redaction/tokens"

// sides returns the config of each side, with the remote endpoint set, so that every pipeline is
// there.
func sides(t *testing.T) map[string]map[string]any {
	guest, err := values.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	host, err := values.ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	env := variable + "=https://c.example:4317\n"
	return map[string]map[string]any{"a guest": rendered(t, guest, env), "the host": rendered(t, host, env)}
}

// Every pipeline of traces or logs masks the tokens' shapes before it sends, right after the
// memory limiter, so that a pipeline added later takes the processor too. Metrics hold no text.
func TestEachPipelineOfTracesAndLogsRedactsTokens(t *testing.T) {
	for side, parsed := range sides(t) {
		pipelines, _ := parsed["service"].(map[string]any)["pipelines"].(map[string]any)
		for name, p := range pipelines {
			processors, _ := p.(map[string]any)["processors"].([]any)
			signal, _, _ := strings.Cut(name, "/")
			has := slices.Contains(processors, any(redaction))
			switch signal {
			case "traces", "logs":
				if len(processors) < 2 || processors[0] != "memory_limiter" || processors[1] != redaction {
					t.Errorf("%s: pipeline %s runs %v, want %s after memory_limiter", side, name, processors, redaction)
				}
			default:
				if has {
					t.Errorf("%s: the metrics pipeline %s runs %s", side, name, redaction)
				}
			}
		}
	}
}

// The processor keeps every key, as it drops what allowed_keys lacks otherwise, and logs no summary
// into the data it sends.
func TestRedactionKeepsEveryKeySilently(t *testing.T) {
	for side, parsed := range sides(t) {
		p := processor(t, parsed)
		if p["allow_all_keys"] != true || p["summary"] != "silent" {
			t.Errorf("%s: %s = %v, want allow_all_keys and summary silent", side, redaction, p)
		}
	}
}

// The patterns, in Go's regexp as the processor runs them, mask each shape in a value and leave
// the rest of it, a SHA-256 in hex among it. A private key's block goes whole, also cut short.
func TestRedactionMasksTokenShapes(t *testing.T) {
	var patterns []*regexp.Regexp
	for _, v := range processor(t, sides(t)["a guest"])["blocked_values"].([]any) {
		patterns = append(patterns, regexp.MustCompile(v.(string)))
	}
	mask := func(s string) string {
		for _, p := range patterns {
			s = p.ReplaceAllString(s, "****")
		}
		return s
	}
	x := strings.Repeat
	// armor is a PEM line, put together here so that no file holds a key's block.
	armor := func(label string) string { return "-----" + label + " PRIVATE KEY-----" }
	pem := armor("BEGIN OPENSSH") + "\nb3BlbnNzaC1rZXk\nAAAA\n" + armor("END OPENSSH")
	for in, want := range map[string]string{
		"gh auth ghp_" + x("a", 36) + " ok":        "gh auth **** ok",
		"gho_" + x("B", 36) + ",ghs_" + x("9", 36): "****,****",
		"t=github_pat_" + x("c1_", 10):             "t=****",
		"key sk-ant-api03-" + x("d-", 20) + " end": "key **** end",
		"AGE-SECRET-KEY-1" + x("Q7", 29) + "\n":    "****\n",
		"before\n" + pem + "\nafter":               "before\n****\nafter",
		"cut " + armor("BEGIN") + "\nMIIEvQIB":     "cut ****",
		"sum " + x("0f", 32):                       "sum " + x("0f", 32),
		"ghp_short and sk-ant-short":               "ghp_short and sk-ant-short",
	} {
		if got := mask(in); got != want {
			t.Errorf("masked %q = %q, want %q", in, got, want)
		}
	}
}

// processor returns the config's redaction processor.
func processor(t *testing.T, parsed map[string]any) map[string]any {
	all, _ := parsed["processors"].(map[string]any)
	p, ok := all[redaction].(map[string]any)
	if !ok {
		t.Fatalf("the config has no processor %s", redaction)
	}
	return p
}
