package values

import (
	"strings"
	"testing"
)

func TestSpanFindsTheLinesOfAKey(t *testing.T) {
	t.Parallel()
	lines := strings.SplitAfter("---\n# a\nWS_DOCKER_LOG_MAX_SIZE: x\n\nWS_VPN_DOMAINS:\n  - git\n- jq\n\n# b\nWS_BASE_LOCALE : y\n"+
		"WS_BASE_LOCALE_NAME: z\n", "\n")
	lines = lines[:len(lines)-1]
	for name, want := range map[string][2]int{
		"WS_DOCKER_LOG_MAX_SIZE": {2, 3}, "WS_VPN_DOMAINS": {4, 7}, "WS_BASE_LOCALE": {9, 10}, "WS_BASE_SWAPPINESS": {11, 11},
	} {
		if start, end := span(lines, name); start != want[0] || end != want[1] {
			t.Errorf("%s: span = %d, %d, want %v", name, start, end, want)
		}
	}
}

func TestSetEditsOneLineAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	const file = "---\n# the machine\nWS_BASE_LOCALE: C\n\n# the link\nWS_VPN_DOMAINS:\n  - one.example\n  - two.example\n\n# the files\n" +
		"WS_ZED_NOFILE: 4096\n"
	for _, tc := range []struct {
		name, data, key, value, want string
	}{
		{"replaces", file, "WS_BASE_LOCALE", "C.UTF-8",
			strings.Replace(file, "LOCALE: C", "LOCALE: C.UTF-8", 1)},
		{"replaces a block list", file, "WS_VPN_DOMAINS", "one.example, three.example",
			strings.Replace(file, "WS_VPN_DOMAINS:\n  - one.example\n  - two.example\n", "WS_VPN_DOMAINS: [one.example, three.example]\n", 1)},
		{"adds at the end", file, "WS_BASE_SWAPPINESS", "20", file + "WS_BASE_SWAPPINESS: 20\n"},
		{"takes a line out", file, "WS_BASE_LOCALE", "", strings.Replace(file, "WS_BASE_LOCALE: C\n", "", 1)},
		{"takes a list out", file, "WS_VPN_DOMAINS", "", strings.Replace(file, "WS_VPN_DOMAINS:\n  - one.example\n  - two.example\n", "", 1)},
		{"leaves a key that no line holds", file, "WS_BASE_SWAPPINESS", "", file},
		{"starts an empty file", "", "WS_BASE_LOCALE", "C", "---\nWS_BASE_LOCALE: C\n"},
		{"ends the last line", "WS_BASE_LOCALE: C", "WS_BASE_SWAPPINESS", "20", "WS_BASE_LOCALE: C\nWS_BASE_SWAPPINESS: 20\n"},
	} {
		got, err := Set([]byte(tc.data), tc.key, tc.value)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
		} else if string(got) != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestSetTwiceChangesNothing(t *testing.T) {
	t.Parallel()
	once, err := Set([]byte("---\n"), "WS_VPN_DOMAINS", "one.example,two.example")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := Set(once, "WS_VPN_DOMAINS", "one.example, two.example")
	if err != nil || string(twice) != string(once) {
		t.Errorf("twice = %q, %v, want %q", twice, err, once)
	}
}

func TestSetRefuses(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, data, key, value, want string
	}{
		{"an unknown key", "", "no_such_key", "1", "no line holds no_such_key"},
		{"a table", "", "WS_CLAUDE_TELEMETRY_ENV", "1", "no line holds WS_CLAUDE_TELEMETRY_ENV"},
		{"a wrong kind", "", "WS_BASE_SWAPPINESS", "ten", "a whole number"},
		{"a broken file", "WS_BASE_LOCALE: [\n", "WS_BASE_SWAPPINESS", "20", "yaml"},
		{"a key of a quoted name", "\"WS_BASE_LOCALE\": C\n", "WS_BASE_LOCALE", "D", "edit it by hand"},
		{"a document that ended", "WS_BASE_SWAPPINESS: 20\n...\n", "WS_BASE_LOCALE", "C", "edit it by hand"},
	} {
		if _, err := Set([]byte(tc.data), tc.key, tc.value); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}
