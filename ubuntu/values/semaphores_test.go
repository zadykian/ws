package values

import (
	"maps"
	"strings"
	"testing"
)

func TestSemaphoresDefaultEmpty(t *testing.T) {
	t.Parallel()
	h, err := ParseHost(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Semaphores) != 0 {
		t.Errorf("Semaphores = %v, want none", h.Semaphores)
	}
}

func TestSemaphoresFromTheFile(t *testing.T) {
	t.Parallel()
	h, err := ParseHost([]byte("WS_FORKS_SEMAPHORES: {itest: 2, build-go: 4}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Semaphores{"itest": 2, "build-go": 4}); !maps.Equal(h.Semaphores, want) {
		t.Errorf("Semaphores = %v, want %v", h.Semaphores, want)
	}
}

func TestSemaphoresRefuse(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 33)
	for in, want := range map[string]string{
		"{itest: 0}":        "itest is 0",
		"{itest: -1}":       "itest is -1",
		"{itest: 1025}":     "itest is 1025",
		`{itest: "2"}`:      "!!str",
		"{Itest: 1}":        `"Itest"`,
		"{a_b: 1}":          `"a_b"`,
		"{1a: 1}":           `"1a"`,
		"{" + long + ": 1}": long,
	} {
		if _, err := ParseHost([]byte("WS_FORKS_SEMAPHORES: " + in + "\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("WS_FORKS_SEMAPHORES %s = %v, want it to say %q", in, err, want)
		}
	}
}

func TestHostRefusesAnUnknownSemaphoresKey(t *testing.T) {
	t.Parallel()
	if _, err := ParseHost([]byte("WS_SEMAPHORE: {itest: 1}\n")); err == nil || !strings.Contains(err.Error(), "WS_SEMAPHORE") {
		t.Errorf("ParseHost = %v, want the key refused", err)
	}
}
