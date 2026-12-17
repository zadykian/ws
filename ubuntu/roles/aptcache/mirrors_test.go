package aptcache

import (
	"slices"
	"testing"

	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

const (
	archive  = "http://archive.ubuntu.com/ubuntu/"
	security = "http://security.ubuntu.com/ubuntu/"
	ports    = "http://ports.ubuntu.com/ubuntu-ports/"
)

func TestMirrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		sources string
		files   map[string]string
		arch    string
		want    []string
	}{
		{name: "a missing file gives Ubuntu's own on amd64", arch: "amd64", want: []string{archive, security}},
		{name: "a missing file gives ports on arm64", arch: "arm64", want: []string{ports}},
		{
			name: "http words, a slash added, no https and no duplicate",
			sources: "Types: deb\nURIs: http://mirror.example/ubuntu https://tls.example/ubuntu/\n" +
				" http://archive.ubuntu.com/ubuntu/\nSuites: noble\n\nTypes: deb\nuris: http://mirror.example/ubuntu/\n",
			arch: "amd64",
			want: []string{"http://mirror.example/ubuntu/", archive, security},
		},
		{
			name: "a disabled stanza and a deb-src one add nothing",
			sources: "Types: deb\nURIs: http://off.example/ubuntu\nEnabled: no\n\nTypes: deb-src\n" +
				"URIs: http://src.example/ubuntu\n\nTypes: deb deb-src\nEnabled: yes\nURIs: http://on.example/ubuntu\n",
			arch: "amd64",
			want: []string{"http://on.example/ubuntu/", archive, security},
		},
		{
			name:    "a mirror file's first fields, no comment and no https",
			sources: "# URIs: http://commented.example/\nTypes: deb\nURIs: mirror+file:/etc/apt/apt-mirrors.txt\nSuites: noble\n",
			files: map[string]string{"/etc/apt/apt-mirrors.txt": "# mirrors\nhttp://azure.example/ubuntu/\tpriority:1\n\n" +
				"https://tls.example/ubuntu/ priority:2\n  http://other.example/ubuntu priority:3\n"},
			arch: "arm64",
			want: []string{"http://azure.example/ubuntu/", "http://other.example/ubuntu/", ports},
		},
		{
			name:    "a missing mirror file adds nothing",
			sources: "URIs: mirror+file:///etc/apt/gone.txt\n",
			arch:    "amd64",
			want:    []string{archive, security},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := effecttest.NewMachine()
			if tt.sources != "" {
				m.Files[SourcesFile] = []byte(tt.sources)
			}
			for p, c := range tt.files {
				m.Files[p] = []byte(c)
			}
			got, err := Mirrors(m, tt.arch)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("Mirrors = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}
