package conformance

import (
	"fmt"
	"strconv"

	"github.com/thetanil/osif/v2/rng"
)

// RNGVector is one generator test vector (section 9.7): the first outputs of
// step after init, as 32-bit hex, and each output as a unit value u.
type RNGVector struct {
	Seed           uint32    `json:"seed"`
	NoteIndex      uint32    `json:"noteIndex"`
	ModulatorIndex uint32    `json:"modulatorIndex"`
	Outputs        []string  `json:"outputs"`
	Unit           []float64 `json:"unit"`
}

// RNGInputs are the generator inputs written to rng.json: the three vectors
// of section 9.7, then edge cases of each input.
var RNGInputs = [][3]uint32{
	{0, 0, 0},
	{42, 1, 0},
	{4294967295, 7, 3},
	{0, 1, 0},
	{0, 0, 1},
	{1, 0, 0},
	{1234567, 1, 1},
	{1234567, 3, 1},
	{99, 0, 0},
	{0, 4294967295, 0},
	{2147483648, 2147483648, 2147483648},
	{4294967295, 4294967295, 4294967295},
}

// RNGOutputs is the number of outputs per vector in rng.json.
const RNGOutputs = 8

// MakeRNGVector computes a vector with the reference generator.
func MakeRNGVector(seed, noteIndex, modIndex uint32, n int) RNGVector {
	g := rng.New(seed, noteIndex, modIndex)
	v := RNGVector{Seed: seed, NoteIndex: noteIndex, ModulatorIndex: modIndex}
	for range n {
		x := g.Next()
		v.Outputs = append(v.Outputs, fmt.Sprintf("0x%08x", x))
		v.Unit = append(v.Unit, rng.Unit(x))
	}
	return v
}

// ParseOutput parses an output written as 0x-prefixed hex.
func ParseOutput(s string) (uint32, error) {
	x, err := strconv.ParseUint(s, 0, 32)
	return uint32(x), err
}
