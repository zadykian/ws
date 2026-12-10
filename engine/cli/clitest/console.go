package clitest

// Console fakes a terminal where Terminal is set. It sets no mode, has no size and sends no
// resize.
type Console struct {
	Terminal bool
}

// IsTerminal says Terminal.
func (c *Console) IsTerminal() bool { return c.Terminal }

// Raw sets nothing, and its restore restores nothing.
func (*Console) Raw() (func() error, error) { return func() error { return nil }, nil }

// Size is none.
func (*Console) Size() (rows, cols uint16, err error) { return 0, 0, nil }

// Resizes sends none.
func (*Console) Resizes() (<-chan struct{}, func()) { return nil, func() {} }
