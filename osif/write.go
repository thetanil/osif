package osif

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

const flacMagic = "fLaC"

// Block types from the FLAC format.
const (
	blockStreamInfo  = 0
	blockPadding     = 1
	blockApplication = 2
	blockSeekTable   = 3
)

// maxBlockSize is the most data a FLAC metadata block can hold.
const maxBlockSize = 1<<24 - 1

type rawBlock struct {
	typ  byte
	data []byte
}

func (b rawBlock) isOSIF() bool {
	return b.typ == blockApplication && len(b.data) >= 4 && binary.BigEndian.Uint32(b.data) == AppID
}

// osifBlock returns the application block that stores doc.
func osifBlock(doc []byte) rawBlock {
	app := binary.BigEndian.AppendUint32(make([]byte, 0, 4+len(doc)), AppID)
	return rawBlock{typ: blockApplication, data: append(app, doc...)}
}

// splitFLAC separates a native FLAC stream into its metadata blocks and the
// audio frames that follow them.
func splitFLAC(data []byte) ([]rawBlock, []byte, error) {
	if len(data) < 4 || string(data[:4]) != flacMagic {
		return nil, nil, errors.New("not a native FLAC stream (missing fLaC marker)")
	}
	var blocks []rawBlock
	pos := 4
	for {
		if pos+4 > len(data) {
			return nil, nil, errors.New("truncated FLAC metadata")
		}
		hdr := data[pos]
		n := int(data[pos+1])<<16 | int(data[pos+2])<<8 | int(data[pos+3])
		pos += 4
		if pos+n > len(data) {
			return nil, nil, errors.New("truncated FLAC metadata block")
		}
		blocks = append(blocks, rawBlock{typ: hdr & 0x7f, data: data[pos : pos+n]})
		pos += n
		if hdr&0x80 != 0 {
			break
		}
	}
	if len(blocks) == 0 || blocks[0].typ != blockStreamInfo {
		return nil, nil, errors.New("first FLAC metadata block must be STREAMINFO")
	}
	return blocks, data[pos:], nil
}

// StreamInfoAudio reads STREAMINFO from a FLAC stream and returns the audio
// description a document must record for it.
func StreamInfoAudio(data []byte) (Audio, error) {
	blocks, _, err := splitFLAC(data)
	if err != nil {
		return Audio{}, err
	}
	si := blocks[0].data
	if len(si) != 34 {
		return Audio{}, errors.New("STREAMINFO must be 34 bytes")
	}
	// Bytes 10..17 pack: sample rate (20 bits), channels-1 (3), bps-1 (5),
	// total samples (36).
	x := binary.BigEndian.Uint64(si[10:18])
	a := Audio{
		SampleRate:    uint32(x >> 44),
		Channels:      uint8((x>>41)&0x7) + 1,
		BitsPerSample: uint8((x>>36)&0x1f) + 1,
		Frames:        x & (1<<36 - 1),
		MD5:           hex.EncodeToString(si[18:34]),
	}
	if a.MD5 == "00000000000000000000000000000000" {
		return a, errors.New("STREAMINFO has no MD5 signature; re-encode the audio with an encoder that writes one")
	}
	if a.Frames == 0 {
		return a, errors.New("STREAMINFO has no total sample count")
	}
	return a, nil
}

// Embed returns a copy of the FLAC stream with doc stored as its only OSIF
// application block. Any existing OSIF block is replaced; all other metadata
// and the audio frames are kept unchanged.
func Embed(data []byte, doc []byte) ([]byte, error) {
	if len(doc) > MaxDocumentSize {
		return nil, fmt.Errorf("document is %d bytes, more than %d", len(doc), MaxDocumentSize)
	}
	blocks, audio, err := splitFLAC(data)
	if err != nil {
		return nil, err
	}
	out := []rawBlock{blocks[0], osifBlock(doc)}
	for _, b := range blocks[1:] {
		if !b.isOSIF() {
			out = append(out, b)
		}
	}
	return joinFLAC(out, audio)
}

// joinFLAC is the reverse of splitFLAC.
func joinFLAC(blocks []rawBlock, audio []byte) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(flacMagic)
	for i, b := range blocks {
		n := len(b.data)
		if n > maxBlockSize {
			return nil, fmt.Errorf("FLAC metadata block of type %d is %d bytes, more than %d", b.typ, n, maxBlockSize)
		}
		hdr := b.typ
		if i == len(blocks)-1 {
			hdr |= 0x80
		}
		buf.Write([]byte{hdr, byte(n >> 16), byte(n >> 8), byte(n)})
		buf.Write(b.data)
	}
	buf.Write(audio)
	return buf.Bytes(), nil
}

// EncodePCM encodes integer PCM, one slice per channel, as a FLAC stream with
// total sample count and MD5 signature set.
func EncodePCM(samples [][]int32, sampleRate uint32, bitsPerSample int) ([]byte, error) {
	nch := len(samples)
	if nch < 1 || nch > 2 {
		return nil, fmt.Errorf("need 1 or 2 channels, got %d", nch)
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
		SampleRate:    sampleRate,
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
			SampleRate:        sampleRate,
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

type memWriteSeeker struct {
	buf []byte
	pos int
}

func (m *memWriteSeeker) Write(p []byte) (int, error) {
	if need := m.pos + len(p); need > len(m.buf) {
		m.buf = append(m.buf, make([]byte, need-len(m.buf))...)
	}
	copy(m.buf[m.pos:], p)
	m.pos += len(p)
	return len(p), nil
}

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
