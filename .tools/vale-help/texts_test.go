package main

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

func tree(long string) *cobra.Command {
	root := &cobra.Command{Use: "ws", Short: "set up"}
	sub := &cobra.Command{Use: "a", Short: "do a", Long: long}
	sub.Flags().Bool("plan", false, "change nothing")
	root.AddCommand(sub)
	return root
}

func TestTextsOfEachCommandOnce(t *testing.T) {
	t.Parallel()
	got := texts([]*cobra.Command{tree("Have b first."), tree("Have b first."), tree("Have c first.")})
	want := []text{
		{"ws", "short help", "set up"}, {"ws a", "short help", "do a"},
		{"ws a", "long help", "Have b first."}, {"ws a", "--plan's usage", "change nothing"},
		{"ws a", "long help", "Have c first."},
	}
	if !slices.Equal(got, want) {
		t.Errorf("texts = %v, want %v", got, want)
	}
}
