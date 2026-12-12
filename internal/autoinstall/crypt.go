// Package autoinstall writes the answers that set up a new host at its first boot: the installer's
// user-data, or a cloud VM's cloud-config. The Mac writes them for a host, so the package names
// neither side.
package autoinstall

import (
	"bytes"
	"crypto/rand"
	"crypto/sha512"
	"errors"
	"strings"
)

// alphabet is crypt's base 64, which the salt and the hash are written in.
const alphabet = "./0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// rounds is sha-512 crypt's default, which a hash with no rounds= field takes.
const rounds = 5000

// HashPassword returns pw's hash as mkpasswd -m sha-512 writes it, $6$SALT$HASH, with a salt of 16
// characters drawn anew. cloud-init gives it to chpasswd, so that the console takes pw.
func HashPassword(pw []byte) (string, error) {
	if len(pw) == 0 {
		return "", errors.New("the password is empty")
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // crypto/rand's Read never fails
	for i, r := range salt {
		salt[i] = alphabet[r&0x3f] // 64 divides 256, so each character is as likely
	}
	return sha512Crypt(pw, string(salt)), nil
}

// sha512Crypt is Ulrich Drepper's SHA-crypt with SHA-512, at the default rounds, of a salt of 16
// characters at most.
func sha512Crypt(pw []byte, salt string) string {
	s := []byte(salt)
	b := sum(pw, s, pw)
	a := sha512.New()
	a.Write(pw)
	a.Write(s)
	a.Write(cycle(b, len(pw)))
	for n := len(pw); n > 0; n >>= 1 {
		if n&1 == 1 {
			a.Write(b)
		} else {
			a.Write(pw)
		}
	}
	digest := a.Sum(nil)
	p := cycle(sum(bytes.Repeat(pw, len(pw))), len(pw))
	ds := sum(bytes.Repeat(s, 16+int(digest[0])))
	sp := cycle(ds, len(s))
	for i := range rounds {
		c := sha512.New()
		if i&1 == 1 {
			c.Write(p)
		} else {
			c.Write(digest)
		}
		if i%3 != 0 {
			c.Write(sp)
		}
		if i%7 != 0 {
			c.Write(p)
		}
		if i&1 == 1 {
			c.Write(digest)
		} else {
			c.Write(p)
		}
		digest = c.Sum(nil)
	}
	return "$6$" + salt + "$" + encode(digest)
}

// order is the spec's order of the digest's bytes, three to four characters.
var order = [21][3]int{
	{0, 21, 42}, {22, 43, 1}, {44, 2, 23}, {3, 24, 45}, {25, 46, 4}, {47, 5, 26}, {6, 27, 48},
	{28, 49, 7}, {50, 8, 29}, {9, 30, 51}, {31, 52, 10}, {53, 11, 32}, {12, 33, 54}, {34, 55, 13},
	{56, 14, 35}, {15, 36, 57}, {37, 58, 16}, {59, 17, 38}, {18, 39, 60}, {40, 61, 19}, {62, 20, 41},
}

// encode writes the digest in crypt's base 64, low bits first, in the spec's order.
func encode(d []byte) string {
	var b strings.Builder
	put := func(w uint32, n int) {
		for range n {
			b.WriteByte(alphabet[w&0x3f])
			w >>= 6
		}
	}
	for _, o := range order {
		put(uint32(d[o[0]])<<16|uint32(d[o[1]])<<8|uint32(d[o[2]]), 4)
	}
	put(uint32(d[63]), 2)
	return b.String()
}

// sum is the SHA-512 of the parts in order.
func sum(parts ...[]byte) []byte {
	h := sha512.New()
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// cycle returns n bytes of b over and over.
func cycle(b []byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b[i%len(b)]
	}
	return out
}
