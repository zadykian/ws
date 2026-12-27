//go:build !release

package setup

// embedded is empty in a build that is no release's, which runs the tree in place.
var embedded []byte
