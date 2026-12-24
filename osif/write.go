package osif

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// EncodePCM encodes integer PCM, one slice per channel, as a FLAC stream with
// total sample count and MD5 signature set. It compresses the audio with FLAC's
// fixed predictors only, so other encoders, such as libFLAC, usually make
// smaller files.
func EncodePCM(samples [][]int32, sampleRate, bitsPerSample int) ([]byte, error) {
	nch := len(samples)
	if nch < 1 || nch > 2 {
		return nil, fmt.Errorf("need 1 or 2 channels, got %d", nch)
	}
	// Larger values do not fit their STREAMINFO fields and would be cut short.
	if sampleRate <= 0 || sampleRate >= 1<<20 {
		return nil, fmt.Errorf("sample rate must be 1 to %d, got %d", 1<<20-1, sampleRate)
	}
	if bitsPerSample < 4 || bitsPerSample > 32 {
		return nil, fmt.Errorf("bits per sample must be 4 to 32, got %d", bitsPerSample)
	}
	n := len(samples[0])
	for _, ch := range samples {
		if len(ch) != n {
			return nil, errors.New("channels differ in length")
		}
	}
	const block = 4096
	info := &meta.StreamInfo{
		BlockSizeMin:  block,
		BlockSizeMax:  block,
		SampleRate:    uint32(sampleRate),
		NChannels:     uint8(nch),
		BitsPerSample: uint8(bitsPerSample),
	}
	ws := &memWriteSeeker{}
	enc, err := flac.NewEncoder(ws, info)
	if err != nil {
		return nil, err
	}
	chans := frame.ChannelsMono
	if nch == 2 {
		chans = frame.ChannelsLR
	}
	for off := 0; off < n; off += block {
		end := min(off+block, n)
		fr := &frame.Frame{Header: frame.Header{
			HasFixedBlockSize: true,
			BlockSize:         uint16(end - off),
			SampleRate:        uint32(sampleRate),
			Channels:          chans,
			BitsPerSample:     uint8(bitsPerSample),
		}}
		for ch := 0; ch < nch; ch++ {
			s := append([]int32(nil), samples[ch][off:end]...)
			fr.Subframes = append(fr.Subframes, &frame.Subframe{
				SubHeader: frame.SubHeader{Pred: frame.PredVerbatim},
				Samples:   s,
				NSamples:  len(s),
			})
		}
		if err := enc.WriteFrame(fr); err != nil {
			return nil, err
		}
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	setBlockSizes(ws.buf, block)
	return ws.buf, nil
}

// setBlockSizes corrects the STREAMINFO block sizes the encoder wrote. FLAC
// does not count the last block in the minimum (RFC 9639, section 8.2), but
// the encoder does. A minimum below the maximum tells a decoder that block
// sizes vary, and libFLAC then cannot turn frame numbers into sample numbers
// and fails to seek.
func setBlockSizes(stream []byte, block uint16) {
	const minSize, maxSize = 8, 10 // after the marker and the block header
	binary.BigEndian.PutUint16(stream[minSize:], block)
	binary.BigEndian.PutUint16(stream[maxSize:], block)
}

// memWriteSeeker is an io.WriteSeeker over a byte slice that grows. The
// encoder seeks back to fill in STREAMINFO once it has written the audio.
type memWriteSeeker struct {
	buf []byte
	pos int
}

// Write implements io.Writer. It overwrites from the current position and
// grows the slice as needed.
func (m *memWriteSeeker) Write(p []byte) (int, error) {
	if need := m.pos + len(p); need > len(m.buf) {
		m.buf = append(m.buf, make([]byte, need-len(m.buf))...)
	}
	copy(m.buf[m.pos:], p)
	m.pos += len(p)
	return len(p), nil
}

// Seek implements io.Seeker.
func (m *memWriteSeeker) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
		m.pos = int(off)
	case io.SeekCurrent:
		m.pos += int(off)
	case io.SeekEnd:
		m.pos = len(m.buf) + int(off)
	}
	if m.pos < 0 {
		return 0, errors.New("negative seek")
	}
	return int64(m.pos), nil
}
