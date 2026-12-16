package ikewardinstall_test

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/ikewardinstall"
)

func TestArgsNameTheFilesAndEachDomainAndFloor(t *testing.T) {
	t.Parallel()
	got := ikewardinstall.Args("/run/p/lab", "10.0.0.53", []string{"corp.example", "lab.example"},
		[]string{"10.0.0.0/8", "172.16.0.0/12"})
	want := []string{"install", "--p12", "/run/p/lab.p12", "--sswan", "/run/p/lab.sswan", "--dns", "10.0.0.53",
		"--domain=corp.example", "--domain=lab.example", "--floor=10.0.0.0/8", "--floor=172.16.0.0/12"}
	if !slices.Equal(got, want) {
		t.Errorf("Args = %q, want %q", got, want)
	}
}

// base64 without -w0 wraps its lines, which a value set by hand keeps.
func TestDecodeP12TakesWrappedBase64(t *testing.T) {
	t.Parallel()
	text := base64.StdEncoding.EncodeToString([]byte("the .p12's bytes"))
	got, err := ikewardinstall.DecodeP12(text[:8] + "\n" + text[8:] + "\n")
	if err != nil || string(got) != "the .p12's bytes" {
		t.Errorf("DecodeP12 = %q, %v; want the bytes", got, err)
	}
}

func TestDecodeP12NamesTheInputAndNoValue(t *testing.T) {
	t.Parallel()
	_, err := ikewardinstall.DecodeP12("not-base64-secret!")
	if err == nil || !strings.Contains(err.Error(), ikewardinstall.P12Var) || strings.Contains(err.Error(), "secret") {
		t.Errorf("DecodeP12 = %v; want an error naming %s and no value", err, ikewardinstall.P12Var)
	}
}
