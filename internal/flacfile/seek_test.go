package flacfile

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

func samplesOf(pts []SeekPoint) []uint64 {
	var s []uint64
	for _, p := range pts {
		s = append(s, p.Sample)
	}
	return s
}

// checkPoints checks that each point leads to the frame it describes, using
// the decoder, which knows nothing of ScanFrames.
func checkPoints(t *testing.T, audio []byte, pts []SeekPoint) {
	t.Helper()
	for _, p := range pts {
		fr, err := frame.Parse(bytes.NewReader(audio[p.Offset:]))
		if err != nil {
			t.Errorf("point %+v: %v", p, err)
			continue
		}
		if fr.BlockSize != p.Size {
			t.Errorf("point %+v: the frame has %d samples", p, fr.BlockSize)
		}
	}
}

// TestScanFrames checks streams with fixed and variable block sizes, with
// enough frames for numbers of several bytes, against what was encoded.
func TestScanFrames(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for _, variable := range []bool{false, true} {
		var buf bytes.Buffer
		enc, err := flac.NewEncoder(&buf, &meta.StreamInfo{BlockSizeMin: 16, BlockSizeMax: 4608, SampleRate: 44100, NChannels: 1, BitsPerSample: 16})
		if err != nil {
			t.Fatal(err)
		}
		var want []uint64
		total := 0
		for range 3000 {
			n := 16
			if variable {
				n = []int{16, 100, 192, 256, 300, 576, 1024, 4608}[rnd.Intn(8)]
			}
			want = append(want, uint64(total))
			total += n
			s := make([]int32, n)
			for i := range s {
				s[i] = int32(rnd.Intn(1<<16) - 1<<15)
			}
			// Audio that looks like the start of a frame.
			s[3], s[4] = -8, -13816
			if err := enc.WriteFrame(&frame.Frame{
				Header:    frame.Header{HasFixedBlockSize: !variable, BlockSize: uint16(n), SampleRate: 44100, Channels: frame.ChannelsMono, BitsPerSample: 16},
				Subframes: []*frame.Subframe{{SubHeader: frame.SubHeader{Pred: frame.PredVerbatim}, Samples: s, NSamples: n}},
			}); err != nil {
				t.Fatal(err)
			}
		}
		if err := enc.Close(); err != nil {
			t.Fatal(err)
		}
		_, audio, err := Split(buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		frames, err := ScanFrames(audio, uint64(total))
		if err != nil {
			t.Fatalf("variable %v: %v", variable, err)
		}
		if !reflect.DeepEqual(samplesOf(frames), want) {
			t.Errorf("variable %v: wrong frames", variable)
		}
		checkPoints(t, audio, frames)
		if _, err := ScanFrames(audio, uint64(total)+1); err == nil {
			t.Error("accepted a wrong total")
		}
	}
}
