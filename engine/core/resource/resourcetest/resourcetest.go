// Package resourcetest holds what the tests of the resource packages share: applying resources
// and stating a pin's sum. A failure names the call that made it, as no test function hides a
// frame.
package resourcetest

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/zadykian/ws/engine/core/resource"
	"github.com/zadykian/ws/engine/core/step"
)

// ApplyAll plans r, applies each change in order and returns what each change shows. It fails the
// test where the plan or an apply fails.
func ApplyAll(t testing.TB, r resource.Resource) []string {
	changes, err := r.Plan(context.Background())
	if err != nil {
		t.Fatalf("resourcetest.ApplyAll: plan: %v", err)
	}
	var shown []string
	for _, c := range changes {
		shown = append(shown, c.String())
		if err := c.Apply(context.Background()); err != nil {
			t.Fatalf("resourcetest.ApplyAll: apply %q: %v", c, err)
		}
	}
	return shown
}

// Settle plans each of rs in order, as a procedure does, applies its changes and returns each
// change's step.Headline. It fails the test where a plan or an apply fails.
func Settle(t testing.TB, rs []resource.Resource) []string {
	var heads []string
	for _, r := range rs {
		changes, err := r.Plan(context.Background())
		if err != nil {
			t.Fatalf("resourcetest.Settle: plan: %v", err)
		}
		for _, c := range changes {
			heads = append(heads, step.Headline(c))
			if err := c.Apply(context.Background()); err != nil {
				t.Fatalf("resourcetest.Settle: apply %q: %v", step.Headline(c), err)
			}
		}
	}
	return heads
}

// SumOf returns the hex SHA-256 of body, as a pin states it.
func SumOf(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }
