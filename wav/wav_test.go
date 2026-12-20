package wav

import (
	"bytes"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, bits := range []int{16, 24} {
		in := [][]float64{{0, 0.5, -0.5, -1, 2}, {0.25, -0.25, 0, 1, -2}}
		var buf bytes.Buffer
		clipped, err := Write(&buf, in, 48000, bits)
		if err != nil {
			t.Fatal(err)
		}
		if clipped != 3 { // 1.0 and both ±2 are out of range
			t.Errorf("%d-bit: clipped %d, want 3", bits, clipped)
		}
		p, err := Read(&buf)
		if err != nil {
			t.Fatal(err)
		}
		full := int32(1) << (bits - 1)
		if p.SampleRate != 48000 || p.BitsPerSample != bits || len(p.Samples) != 2 {
			t.Fatalf("%d-bit header: %+v", bits, p)
		}
		want := []int32{0, full / 2, -full / 2, -full, full - 1}
		for i, w := range want {
			if p.Samples[0][i] != w {
				t.Errorf("%d-bit sample %d: %d, want %d", bits, i, p.Samples[0][i], w)
			}
		}
	}
}
