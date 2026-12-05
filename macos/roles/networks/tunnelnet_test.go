package networks

import (
	"slices"
	"strings"
	"testing"
)

func TestResolverText(t *testing.T) {
	if got, want := resolverText([]string{"10.0.0.1", "10.0.0.2"}),
		resolverHeader+"\nnameserver 10.0.0.1\nnameserver 10.0.0.2\n"; got != want {
		t.Errorf("resolverText = %q; want %q", got, want)
	}
}

func TestResolverHeaderNamesTheKey(t *testing.T) {
	if want := "from WS_RESOLVERS."; !strings.HasSuffix(resolverHeader, want) {
		t.Errorf("resolverHeader = %q; want it to end with %q", resolverHeader, want)
	}
}

func TestResolvers(t *testing.T) {
	got := resolvers("a.test=10.0.0.1,10.0.0.2 b.test=10.0.0.3")
	want := []resolver{{"a.test", []string{"10.0.0.1", "10.0.0.2"}}, {"b.test", []string{"10.0.0.3"}}}
	if !slices.EqualFunc(got, want, func(a, b resolver) bool {
		return a.Domain == b.Domain && slices.Equal(a.Addresses, b.Addresses)
	}) {
		t.Errorf("resolvers = %v; want %v", got, want)
	}
}
