package wire

import "testing"

func TestJumpIsTheNcToAForksOwnSshd(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		argv []string
		want bool
	}{
		{[]string{"nc", "127.0.0.1", "22"}, true},
		{[]string{"/usr/bin/nc", "localhost", "22"}, true},
		{[]string{"ws", "ubuntu", "guest", "fork", "exec", "main-3", "--", "nc", "127.0.0.1", "22"}, true},
		{[]string{"nc", "127.0.0.1", "5432"}, false},
		{[]string{"nc", "192.0.2.1", "22"}, false},
		{[]string{"127.0.0.1", "22"}, false},
		{nil, false},
	} {
		if got := Jump(c.argv); got != c.want {
			t.Errorf("Jump(%q) = %v, want %v", c.argv, got, c.want)
		}
	}
}
