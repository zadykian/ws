package cli

import (
	"runtime/debug"
	"testing"
)

func TestVersionOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		tag  string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"no build info", "", nil, false, "devel"},
		{"devel", "", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "devel"},
		{"empty", "", &debug.BuildInfo{}, true, "devel"},
		{"tag", "", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, true, "v0.1.0"},
		{"pseudo", "", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.1-0.20261101120000-8d1e5310abcd+dirty"}},
			true, "v0.1.1-0.20261101120000-8d1e5310abcd+dirty"},
		{"stamped", "v2.0.0", &debug.BuildInfo{Main: debug.Module{Version: "v1.0.2-0.20261220161925-2c326ac32d9a"}}, true,
			"v2.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionOf(tt.tag, tt.info, tt.ok); got != tt.want {
				t.Errorf("versionOf = %q, want %q", got, tt.want)
			}
		})
	}
}
