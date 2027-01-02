package clitest

import (
	"errors"
	"io"
)

// Console fakes a terminal where Terminal is set, and one that each output shows on where Output is.
// It sets no mode, has no size and sends no resize. ReadPassword serves Passwords in order.
type Console struct {
	Terminal  bool
	Output    bool
	Passwords [][]byte
}

// ReadPassword returns the next of Passwords, and an error past the last.
func (c *Console) ReadPassword() ([]byte, error) {
	if len(c.Passwords) == 0 {
		return nil, errors.New("clitest: no password left")
	}
	pw := c.Passwords[0]
	c.Passwords = c.Passwords[1:]
	return pw, nil
}

// IsTerminal says Terminal.
func (c *Console) IsTerminal() bool { return c.Terminal }

// Shows says Output.
func (c *Console) Shows(io.Writer) bool { return c.Output }

// Raw sets nothing, and its restore restores nothing.
func (*Console) Raw() (func() error, error) { return func() error { return nil }, nil }

// Size is none.
func (*Console) Size() (rows, cols uint16, err error) { return 0, 0, nil }

// Resizes sends none.
func (*Console) Resizes() (<-chan struct{}, func()) { return nil, func() {} }
