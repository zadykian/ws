package probe

import "testing"

func TestGrantedReadsTheStatusTrailer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		headers string
		want    bool
	}{
		{"a status of 0", "HTTP/2 200\r\ncontent-type: application/grpc\r\n\r\ngrpc-status: 0\r\n", true},
		{"a status of 0 in capitals", "Grpc-Status: 0\r\n", true},
		{"a status of 12", "HTTP/2 200\r\ngrpc-status: 12\r\n", false},
		{"a status that starts with 0", "grpc-status: 01\r\n", false},
		{"no status", "HTTP/2 404\r\n", false},
	} {
		if got := granted(c.headers); got != c.want {
			t.Errorf("%s: got %t, want %t", c.name, got, c.want)
		}
	}
}
