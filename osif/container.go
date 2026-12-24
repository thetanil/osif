package osif

import (
	"bufio"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/mewkiz/flac/frame"
	"github.com/thetanil/osif/v2/osifmeta"
)

// File is a decoded OSIF file.
type File struct {
	// Info is the header: the document and the audio format.
	osifmeta.Info
	// Samples holds the decoded audio, one slice of Frames integers per
	// channel.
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
	f := &File{Info: *info}
	if err := decodeAudio(br, f); err != nil {
		return nil, err
	}
	return f, nil
}

// preallocFrames is the most frames decodeAudio makes room for before it has
// decoded any. STREAMINFO can claim 2^36 frames in a file of a few bytes, so
// the claim alone must not size an allocation.
const preallocFrames = 1 << 20

// decodeAudio decodes the FLAC frames that follow the header into f.Samples,
// and checks them against STREAMINFO: the frame count, the format of every
// frame, and the MD5 signature of the decoded audio.
//
// The stream is untrusted. Memory grows only with audio actually decoded, a
// frame that disagrees with STREAMINFO is an error, and a panic in the decoder
// on malformed data is returned as an error.
func decodeAudio(r io.Reader, f *File) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("decoding FLAC audio: malformed frame: %v", p)
		}
	}()
	f.Samples = make([][]int32, f.Channels)
	for ch := range f.Samples {
		f.Samples[ch] = make([]int32, 0, min(f.Frames, preallocFrames))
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
		if len(fr.Subframes) != f.Channels || int(fr.BitsPerSample) != f.BitsPerSample {
			return fmt.Errorf("FLAC frame has %d channels of %d bits, STREAMINFO says %d of %d",
				len(fr.Subframes), fr.BitsPerSample, f.Channels, f.BitsPerSample)
		}
		fr.Hash(sum)
		for ch, sub := range fr.Subframes {
			f.Samples[ch] = append(f.Samples[ch], sub.Samples...)
		}
		if int64(len(f.Samples[0])) > f.Frames {
			return fmt.Errorf("FLAC audio has more than the %d frames STREAMINFO says", f.Frames)
		}
	}
	if got := int64(len(f.Samples[0])); got != f.Frames {
		return fmt.Errorf("decoded %d frames, STREAMINFO says %d", got, f.Frames)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != f.MD5 {
		return fmt.Errorf("decoded audio MD5 %s does not match STREAMINFO %s", got, f.MD5)
	}
	return nil
}
