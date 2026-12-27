package store

import (
	"encoding/hex"
	"slices"
	"testing"
)

// A binary property list, from two addresses, one with a letter that is not ASCII.
func TestAddresses(t *testing.T) {
	b, _ := hex.DecodeString("62706c6973743030a201025f102968747470733a2f2f6578616d706c652e6f72672f612e7064663f69643d37267369673d6162636465666f101500680074007400700073003a002f002f006500780061006d0070006c0065002e006f00720067002f9875080b370000000000000101000000000000000300000000000000000000000000000064")
	if got, want := addresses(b), []string{"https://example.org/a.pdf?id=7", "https://example.org/%E9%A1%B5"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range b { // a damaged note must never stop a put
		addresses(b[:i])
		c := slices.Clone(b)
		c[i] ^= 0xff
		addresses(c)
	}
}
