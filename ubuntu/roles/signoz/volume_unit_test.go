package signoz_test

import (
	"os"
	"strings"
	"testing"

	"github.com/zadykian/ws/ubuntu/roles/signoz"
)

// The mount unit names the paths that Volume makes. Its options keep the size fixed. No discard
// punches the image hollow. A read-only remount on an error stops ClickHouse's writes and spares
// the root.
func TestTheMountUnitMountsTheImageWhereTheVolumeIs(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile("files/var-lib-ws-signoz-clickhouse.mount")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"What=" + signoz.VolumeImage + "\n", "Where=" + signoz.VolumeMount + "\n", "Type=ext4\n",
		"Options=loop,noatime,nodev,nosuid,noinit_itable,errors=remount-ro\n", "WantedBy=local-fs.target\n",
	} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the mount unit lacks %q", want)
		}
	}
	if strings.Contains(string(text), "discard") || strings.Contains(string(text), "RequiredBy") {
		t.Error("the mount unit holds discard or RequiredBy")
	}
}
