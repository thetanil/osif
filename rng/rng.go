// Package rng implements the random number generator of OSIF section 9.7:
// xoshiro128** seeded through a 32-bit mixing function. All arithmetic is
// 32-bit unsigned and wraps.
package rng

import "math/bits"

const golden = 0x9E3779B9

func mix(z uint32) uint32 {
	z = (z ^ (z >> 16)) * 0x85EBCA6B
	z = (z ^ (z >> 13)) * 0xC2B2AE35
	return z ^ (z >> 16)
}

// Gen is one xoshiro128** generator. Every modulator of every voice has its own.
type Gen struct {
	s [4]uint32
}

// New seeds a generator from the instrument seed, the note index and the
// modulator index, as init() in section 9.7.
func New(seed, noteIndex, modulatorIndex uint32) *Gen {
	g := &Gen{}
	a := mix(seed + golden)
	a = mix((a ^ noteIndex) + golden)
	a = mix((a ^ modulatorIndex) + golden)
	for i := range g.s {
		a += golden
		g.s[i] = mix(a)
	}
	if g.s == [4]uint32{} {
		g.s[0] = 1
	}
	return g
}

// Next returns the next 32-bit output (step() in section 9.7).
func (g *Gen) Next() uint32 {
	s := &g.s
	result := bits.RotateLeft32(s[1]*5, 7) * 9
	t := s[1] << 9
	s[2] ^= s[0]
	s[3] ^= s[1]
	s[1] ^= s[2]
	s[0] ^= s[3]
	s[2] ^= t
	s[3] = bits.RotateLeft32(s[3], 11)
	return result
}

// Unit converts an output to a value u with 0 <= u < 1, as (n >> 8) / 2^24.
func Unit(n uint32) float64 {
	return float64(n>>8) / (1 << 24)
}

// Float returns the next output as a unit value.
func (g *Gen) Float() float64 { return Unit(g.Next()) }
