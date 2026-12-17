package values

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/zadykian/ws/ubuntu/handles"
)

func TestRegistryDefaults(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}; !slices.Equal(h.Registry.Mirrors, want) {
		t.Errorf("Registry = %+v, want %q", h.Registry, want)
	}
}

func TestRegistryDefaultsToShares(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil || h.Registry.Mirror != "5%" || h.Registry.Cache != "5%" {
		t.Fatalf("Registry = %+v, %v; want 5%% of the pool each", h.Registry, err)
	}
	if sized := h.Sized(100 << 30).Registry; sized.MirrorBytes() != 5<<30 || sized.CacheBytes() != 5<<30 {
		t.Errorf("sized on 100 GiB: %+v, want 5 GiB each", sized)
	}
	if h, err = ParseHost([]byte("WS_REGISTRY: {mirror: 4GiB, cache: 1GiB}\n")); err != nil || h.Registry.CacheBytes() != 1<<30 || h.Registry.MirrorBytes() != 4<<30 {
		t.Errorf("Registry = %+v, %v; want a cache of 1GiB and mirrors of 4GiB", h.Registry, err)
	}
}

// A file names the keys it changes, and a key it leaves keeps its default.
func TestRegistryKeepsDefaultsOfAPartialMapping(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_REGISTRY: {mirror: 4GiB}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Registry.Mirrors) != 3 || h.Registry.Mirror != "4GiB" {
		t.Errorf("Registry = %+v", h.Registry)
	}
	h, err = ParseHost([]byte("WS_REGISTRY: {mirrors: [quay.io]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.Registry.Mirrors, []string{"quay.io"}) || h.Registry.Mirror != "5%" {
		t.Errorf("Registry = %+v", h.Registry)
	}
	if h, err = ParseHost([]byte("WS_REGISTRY: {mirrors: []}\n")); err != nil || len(h.Registry.Mirrors) != 0 {
		t.Errorf("an empty list = %+v, %v; want no mirror", h.Registry, err)
	}
}

func TestRegistryRefusesAMirror(t *testing.T) {
	t.Parallel()
	many := "[" + strings.TrimSuffix(strings.Repeat("a.io, ", 100), ", ") + "]"
	for in, want := range map[string]string{
		"{mirrors: [localhost]}":                   `"localhost"`,
		"{mirrors: [GHCR.io]}":                     `"GHCR.io"`,
		"{mirrors: ['https://ghcr.io']}":           "no scheme",
		"{mirrors: ['ghcr.io:5000']}":              `"ghcr.io:5000"`,
		"{mirrors: [ghcr.io, ghcr.io]}":            "ghcr.io twice",
		"{mirrors: ['-a.io']}":                     `"-a.io"`,
		"{mirrors: " + many + "}":                  "100 names",
		"{mirror: 100}":                            `"100"`,
		"{mirror: 100GB}":                          `"100GB"`,
		"{mirror: 0GiB}":                           `"0GiB"`,
		"{mirror: 99999999999GiB}":                 "99999999999GiB",
		"{mirror: 8589934592GiB}":                  "63 bits",
		"{mirror: 16777216TiB}":                    "63 bits",
		"{mirrors: [10.0.0.5]}":                    `"10.0.0.5"`,
		"{mirrors: [127.0.0.1]}":                   `"127.0.0.1"`,
		"{mirrors: [0x7f.1]}":                      `"0x7f.1"`,
		"{cache: 100}":                             `cache is "100"`,
		"{cache: 0GiB}":                            `"0GiB"`,
		"{cache: 8589934592GiB}":                   "63 bits",
		"{mirrors: [ghcr.io], size: 1GiB}":         "size",
		"{mirrors: [ghcr.io], mirror: '1.5GiB'}":   `"1.5GiB"`,
		"{mirrors: [a..io]}":                       `"a..io"`,
		"{mirrors: [' ghcr.io']}":                  `" ghcr.io"`,
		"{mirrors: ['ghcr.io\\nevil: 1']}":         "no scheme",
		"{mirrors: ['ghcr.io/x'], mirror: 100GiB}": `"ghcr.io/x"`,
	} {
		if _, err := ParseHost([]byte("WS_REGISTRY: " + in + "\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("WS_REGISTRY %s = %v, want it to say %q", in, err, want)
		}
	}
}

func TestRemoteOfDockerHub(t *testing.T) {
	t.Parallel()
	for up, want := range map[string]string{
		"docker.io": "https://registry-1.docker.io", "ghcr.io": "https://ghcr.io", "mcr.microsoft.com": "https://mcr.microsoft.com",
	} {
		if got := Remote(up); got != want {
			t.Errorf("Remote(%s) = %s, want %s", up, got, want)
		}
	}
}

// The file holds the Nth mirror at the Nth port, with its upstream as the fallback.
func TestRegistryFileNamesEachMirrorAtItsPort(t *testing.T) {
	t.Parallel()
	f, _ := Registry{Mirrors: []string{"docker.io", "ghcr.io"}}.File(Mirrors{})
	want := []Mirror{
		{Upstream: "docker.io", Server: "https://registry-1.docker.io", Address: "http://127.0.0.1:14401"},
		{Upstream: "ghcr.io", Server: "https://ghcr.io", Address: "http://127.0.0.1:14402"},
	}
	if !slices.Equal(f.Mirror, want) {
		t.Errorf("File = %+v, want %+v", f.Mirror, want)
	}
	if text, err := toml.Marshal(f); err != nil || strings.Contains(string(text), "retired") {
		t.Errorf("a file with no mirror dropped names the retired:\n%s", text)
	}
}

// The last size that fits int64 in bytes is taken, and its dataset is that size.
func TestRegistryTakesTheLargestSizeThatFits(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_REGISTRY: {mirror: 8388607TiB}\n"))
	if err != nil || h.Registry.MirrorBytes() != 8388607<<40 {
		t.Errorf("8388607TiB = %d, %v", h.Registry.MirrorBytes(), err)
	}
}

// A mirror that the last run named keeps its address where the list drops or reorders others. A new
// mirror takes the lowest address that no mirror, live or dropped, holds.
func TestRegistryFileKeepsTheAddressOfAMirror(t *testing.T) {
	t.Parallel()
	prev, _ := Registry{Mirrors: []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}}.File(Mirrors{})
	for _, tt := range []struct {
		list []string
		want map[string]int
	}{
		{[]string{"docker.io", "mcr.microsoft.com"}, map[string]int{"docker.io": 1, "mcr.microsoft.com": 3}},
		{[]string{"mcr.microsoft.com", "docker.io", "ghcr.io"}, map[string]int{"docker.io": 1, "ghcr.io": 2, "mcr.microsoft.com": 3}},
		{[]string{"quay.io", "docker.io", "mcr.microsoft.com"}, map[string]int{"quay.io": 4, "docker.io": 1, "mcr.microsoft.com": 3}},
		{[]string{"ghcr.io", "quay.io", "docker.io", "mcr.microsoft.com", "k8s.io"}, map[string]int{"ghcr.io": 2, "docker.io": 1, "mcr.microsoft.com": 3, "quay.io": 4, "k8s.io": 5}},
	} {
		f, numbers := Registry{Mirrors: tt.list}.File(prev)
		if len(f.Mirror) != len(tt.list) {
			t.Fatalf("%v: File holds %d mirrors", tt.list, len(f.Mirror))
		}
		for i, m := range f.Mirror {
			if m.Upstream != tt.list[i] || numbers[i] != tt.want[m.Upstream] || m.number() != numbers[i] {
				t.Errorf("%v: mirror %d = %s at %d, %s, want %s at %d", tt.list, i, m.Upstream, numbers[i], m.Address, tt.list[i], tt.want[tt.list[i]])
			}
		}
	}
}

// An address that is no mirror's, or that another holds already, is taken for none.
func TestRegistryFileReplacesAnAddressThatIsNoMirrors(t *testing.T) {
	t.Parallel()
	prev := Mirrors{Mirror: []Mirror{
		{Upstream: "docker.io", Address: "http://127.0.0.1:14401"},
		{Upstream: "ghcr.io", Address: "http://127.0.0.1:14401"},
		{Upstream: "quay.io", Address: "http://127.0.0.1:14400"},
		{Upstream: "mcr.microsoft.com", Address: "http://10.0.0.5:14402"},
	}}
	_, numbers := Registry{Mirrors: []string{"docker.io", "ghcr.io", "quay.io", "mcr.microsoft.com"}}.File(prev)
	for i, n := range numbers {
		if n != i+1 {
			t.Errorf("mirror %d at %d, want %d", i, n, i+1)
		}
	}
}

// A dropped mirror's number stays taken, as a fork's Docker keeps the file of its parent's last
// setup. A new mirror at that port would take the fork's pulls of the dropped one. A mirror listed
// again takes its number back.
func TestRegistryFileKeepsTheNumberOfADroppedMirror(t *testing.T) {
	t.Parallel()
	prev, _ := Registry{Mirrors: []string{"docker.io", "ghcr.io", "mcr.microsoft.com"}}.File(Mirrors{})
	f, numbers := Registry{Mirrors: []string{"ghcr.io", "mcr.microsoft.com", "quay.io"}}.File(prev)
	if numbers[2] != 4 {
		t.Errorf("quay.io at %d, want 4, as 1 was docker.io's", numbers[2])
	}
	_, numbers = Registry{Mirrors: []string{"ghcr.io", "quay.io", "docker.io"}}.File(f)
	if numbers[2] != 1 {
		t.Errorf("docker.io listed again at %d, want its 1", numbers[2])
	}
}

// Where every number is live or dropped, a new mirror takes the one dropped first, as the likeliest
// that no fork still names.
func TestRegistryFileTakesTheNumberDroppedFirstWhereNoneIsFree(t *testing.T) {
	t.Parallel()
	var names []string
	for i := 1; i <= handles.MaxMirrors; i++ {
		names = append(names, fmt.Sprintf("r%d.io", i))
	}
	f, _ := Registry{Mirrors: names}.File(Mirrors{})
	f, _ = Registry{Mirrors: slices.Concat(names[:1], names[2:])}.File(f)
	f, _ = Registry{Mirrors: names[2:]}.File(f)
	_, numbers := Registry{Mirrors: slices.Concat(names[2:], []string{"a.io"})}.File(f)
	if numbers[len(numbers)-1] != 2 {
		t.Errorf("a.io at %d, want 2, r2.io's, as the list dropped it first", numbers[len(numbers)-1])
	}
}
