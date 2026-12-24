package rng_test

import (
	"fmt"

	"github.com/thetanil/osif/v2/rng"
)

// The second test vector of section 9.7: seed 42, the first note, the first
// modulator.
func ExampleNew() {
	g := rng.New(42, 1, 0)
	fmt.Printf("%#x %#x %#x\n", g.Next(), g.Next(), g.Next())
	// Output:
	// 0xb3dc99bb 0x74be2fa5 0xdced68a5
}
