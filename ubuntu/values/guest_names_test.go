package values

import (
	"slices"
	"testing"
)

func TestIsGuestNameTakesOneToTwelveCharacters(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"a": true, "ci": true, "build-b": true, "twelve-chars": true,
		"": false, "thirteen-long": false, "Lab": false, "1a": false, "a-": false, "../ci": false, "a/b": false, "a\n": false,
	} {
		if got := IsGuestName(name); got != want {
			t.Errorf("IsGuestName(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestGuestNamesKeepTheListsOrder(t *testing.T) {
	t.Parallel()
	in := Incus{Guests: []Guest{{Name: "main"}, {Name: "ci"}, {Name: "lab"}}}
	if got, want := in.GuestNames(), []string{"main", "ci", "lab"}; !slices.Equal(got, want) {
		t.Errorf("GuestNames() = %q, want %q", got, want)
	}
}
