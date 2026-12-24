package osif

import (
	"bytes"
	"testing"
)

// FuzzRead feeds Read damaged files. Whatever the bytes, Read must return a
// file or an error: no panic, and no allocation sized by a claim in the header.
func FuzzRead(f *testing.F) {
	for _, samples := range [][][]int32{
		{sine(300, 44100, 440, 0.5)},
		{sine(5000, 44100, 440, 0.5), sine(5000, 44100, 660, 0.25)},
	} {
		flac, err := EncodePCM(samples, 44100, 16)
		if err != nil {
			f.Fatal(err)
		}
		file, err := Pack(flac, []byte(`{"regions":[{"id":"a","start":0,"end":300}],"instruments":[]}`))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(file)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Read(bytes.NewReader(data))
		if err != nil {
			return
		}
		if len(file.Samples) != file.Channels || int64(len(file.Samples[0])) != file.Frames {
			t.Fatalf("Read returned %d channels of %d frames for a header of %d and %d",
				len(file.Samples), len(file.Samples[0]), file.Channels, file.Frames)
		}
	})
}
