//go:build !unix

package cli

// Resizes says none where no SIGWINCH is sent.
func (stdinConsole) Resizes() (<-chan struct{}, func()) { return nil, func() {} }
