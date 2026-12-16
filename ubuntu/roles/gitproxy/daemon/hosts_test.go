package daemon

import "testing"

// GitHub's four hosts take the token; codeload, githubusercontent.com's hosts and the listed stores
// of Actions' results pass with none; any other host is neither.
func TestHosts(t *testing.T) {
	t.Parallel()
	cases := map[string][2]bool{
		"api.github.com": {true, false}, "github.com": {true, false}, "gist.github.com": {true, false},
		"uploads.github.com": {true, false}, "codeload.github.com": {false, true},
		"raw.githubusercontent.com": {false, true}, "objects.githubusercontent.com": {false, true},
		"productionresultssa0.blob.core.windows.net":   {false, true},
		"productionresultssa49.blob.core.windows.net":  {false, true},
		"productionresultssa199.blob.core.windows.net": {false, true},
		"productionresultssa20.blob.core.windows.net":  {false, false},
		"productionresultssa99.blob.core.windows.net":  {false, false},
		"productionresultssa007.blob.core.windows.net": {false, false},
		"tenant.blob.core.windows.net":                 {false, false},
		"githubusercontent.com":                        {false, false},
		"a_b.githubusercontent.com":                    {false, false},
		"evil.example":                                 {false, false},
		"127.0.0.1":                                    {false, false},
	}
	for host, want := range cases {
		if got := [2]bool{takesToken(host), open(host)}; got != want {
			t.Errorf("%s: token, open = %v, want %v", host, got, want)
		}
	}
}
