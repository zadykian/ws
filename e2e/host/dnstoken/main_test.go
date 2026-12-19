package main

import (
	"path/filepath"
	"testing"
)

func TestAnEmptyTokenFailsBeforeTheSeal(t *testing.T) {
	t.Parallel()
	err := seal("", filepath.Join(t.TempDir(), "sealed"))
	if err == nil || err.Error() != "the secret WS_CI_DNS_TOKEN is empty" {
		t.Errorf("got %v, want the empty secret named", err)
	}
}
