package clitest

import "sync"

// Console is a fake terminal. Terminal says whether it holds one, of Rows and Cols, and Changes says
// its resizes. It counts the raw modes set and restored, which a test compares.
type Console struct {
	Terminal   bool
	Rows, Cols uint16
	Changes    chan struct{}

	mu             sync.Mutex
	raws, restores int
}

// IsTerminal says Terminal.
func (c *Console) IsTerminal() bool { return c.Terminal }

// Raw counts a raw mode, and its restore counts one restored.
func (c *Console) Raw() (func() error, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.raws++
	return func() error {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.restores++
		return nil
	}, nil
}

// Size is Rows and Cols.
func (c *Console) Size() (rows, cols uint16, err error) { return c.Rows, c.Cols, nil }

// Resizes is Changes.
func (c *Console) Resizes() (<-chan struct{}, func()) { return c.Changes, func() {} }

// Modes returns the raw modes set and those restored.
func (c *Console) Modes() (raws, restores int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.raws, c.restores
}
