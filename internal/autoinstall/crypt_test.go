package autoinstall

import (
	"strings"
	"testing"
)

// The vectors of Drepper's spec at the default rounds, which openssl passwd -6 prints too.
func TestSHA512CryptMatchesTheSpecsVectors(t *testing.T) {
	t.Parallel()
	for _, v := range []struct{ pw, salt, want string }{
		{"Hello world!", "saltstring",
			"$6$saltstring$svn8UoSVapNtMuq1ukKS4tPQd8iKwSMHWjl/O817G3uBnIFNjnQJuesI68u4OTLiBFdcbYEdFCoEOfaS35inz1"},
		{"This is just a test", "toolongsaltstrin",
			"$6$toolongsaltstrin$lQ8jolhgVRVhY4b5pZKaysCLi0QBxGoNeKQzQ3glMhwllF7oGDZxUhx1yxdYcz/e1JSbq3y6JMxxl8audkUEm0"},
	} {
		if got := sha512Crypt([]byte(v.pw), v.salt); got != v.want {
			t.Errorf("sha512Crypt(%q, %q) = %s, want %s", v.pw, v.salt, got, v.want)
		}
	}
}

func TestHashPasswordSaltsEachHash(t *testing.T) {
	t.Parallel()
	pw := []byte("made-up console password")
	a, errA := HashPassword(pw)
	b, errB := HashPassword(pw)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	if a == b || !strings.HasPrefix(a, "$6$") || !strings.HasPrefix(b, "$6$") {
		t.Errorf("hashes %s and %s; want two $6$ hashes that differ", a, b)
	}
	parts := strings.Split(a, "$")
	if len(parts) != 4 || len(parts[2]) != 16 || sha512Crypt(pw, parts[2]) != a {
		t.Errorf("hash %s is not sha512Crypt of its own salt", a)
	}
	if _, err := HashPassword(nil); err == nil {
		t.Error("HashPassword took an empty password")
	}
}
