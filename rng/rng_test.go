package rng

import "testing"

// Test vectors from section 9.7.
func TestVectors(t *testing.T) {
	cases := []struct {
		seed, note, mod uint32
		want            [3]uint32
	}{
		{0, 0, 0, [3]uint32{0xf4f68d2b, 0xaf7616d4, 0x23e1641e}},
		{42, 1, 0, [3]uint32{0xb3dc99bb, 0x74be2fa5, 0xdced68a5}},
		{4294967295, 7, 3, [3]uint32{0xedbcc059, 0xee4d9758, 0x34ff3ec3}},
	}
	for _, c := range cases {
		g := New(c.seed, c.note, c.mod)
		for i, w := range c.want {
			if got := g.Next(); got != w {
				t.Errorf("seed=%d note=%d mod=%d output %d: got %#08x, want %#08x", c.seed, c.note, c.mod, i, got, w)
			}
		}
	}
}

func TestUnit(t *testing.T) {
	if Unit(0) != 0 {
		t.Fatal("Unit(0) != 0")
	}
	if u := Unit(0xffffffff); u >= 1 || u < 0.9999 {
		t.Fatalf("Unit(max) = %v", u)
	}
}
