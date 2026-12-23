package osif

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"os"

	"github.com/mewkiz/flac/frame"
	"github.com/thetanil/osif/osifmeta"
)

// File is a decoded OSIF file.
type File struct {
	Doc *Document
	// RawDoc is the document exactly as stored.
	RawDoc []byte
	// StreamInfo values.
	SampleRate    uint32
	Channels      int
	BitsPerSample int
	Frames        int64
	MD5           [16]byte
	// Samples holds the decoded audio per channel, as integers.
	Samples [][]int32
}

// Sample returns the value of channel ch at frame i as a float in [-1, 1).
func (f *File) Sample(ch int, i int64) float64 {
	return float64(f.Samples[ch][i]) / float64(int64(1)<<(f.BitsPerSample-1))
}

// ReadFile reads, decodes and validates an OSIF file.
func ReadFile(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Read(bytes.NewReader(data))
}

// Read reads, decodes and validates an OSIF file. It checks the container and
// the integrity fields, and rejects unknown major versions (section 11,
// Reader). It returns an error rather than a partial result when the document
// is invalid.
func Read(r io.Reader) (*File, error) {
	// ReadInfo leaves a bufio.Reader at the first audio frame.
	br := bufio.NewReader(r)
	info, err := osifmeta.ReadInfo(br)
	if err != nil {
		return nil, err
	}
	f := &File{
		Doc:           info.Doc,
		RawDoc:        info.RawDoc,
		SampleRate:    info.SampleRate,
		Channels:      info.Channels,
		BitsPerSample: info.BitsPerSample,
		Frames:        info.Frames,
		MD5:           info.MD5,
	}
	if err := decodeAudio(br, f); err != nil {
		return nil, err
	}
	return f, nil
}

func decodeAudio(r io.Reader, f *File) error {
	f.Samples = make([][]int32, f.Channels)
	for ch := range f.Samples {
		f.Samples[ch] = make([]int32, 0, f.Frames)
	}
	sum := md5.New()
	for {
		fr, err := frame.Parse(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("decoding FLAC audio: %w", err)
		}
		fr.Hash(sum)
		for ch, sub := range fr.Subframes {
			f.Samples[ch] = append(f.Samples[ch], sub.Samples...)
		}
	}
	if got := int64(len(f.Samples[0])); got != f.Frames {
		return fmt.Errorf("decoded %d frames, STREAMINFO says %d", got, f.Frames)
	}
	var got [16]byte
	copy(got[:], sum.Sum(nil))
	if got != f.MD5 {
		return fmt.Errorf("decoded audio MD5 %x does not match STREAMINFO %x", got, f.MD5)
	}
	return nil
}
