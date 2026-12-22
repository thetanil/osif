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
	blockApplication = 2
)

type rawBlock struct {
	typ  byte
	data []byte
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
	app := make([]byte, 4+len(doc))
	binary.BigEndian.PutUint32(app, AppID)
	copy(app[4:], doc)

	out := []rawBlock{blocks[0], {typ: blockApplication, data: app}}
	for _, b := range blocks[1:] {
		if b.typ == blockApplication && len(b.data) >= 4 && binary.BigEndian.Uint32(b.data) == AppID {
			continue
		}
		out = append(out, b)
	}
	var buf bytes.Buffer
	buf.WriteString(flacMagic)
	for i, b := range out {
		hdr := b.typ
		if i == len(out)-1 {
			hdr |= 0x80
		}
		n := len(b.data)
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
	setMinBlockSizes(ws.buf, block)
	return ws.buf, nil
}

// setMinBlockSizes corrects the STREAMINFO block sizes the encoder wrote when
// the last block has fewer than 16 frames. FLAC does not count the last block
// in the minimum, and allows no block size below 16 in STREAMINFO (RFC 9639,
// section 8.2), but the encoder counts every block. Sizes of 16 and over are
// left as the encoder wrote them, so that all other audio encodes to the same
// bytes as in earlier versions.
func setMinBlockSizes(stream []byte, block uint16) {
	const minSize, maxSize = 8, 10 // after the marker and the block header
	for _, off := range []int{minSize, maxSize} {
		if binary.BigEndian.Uint16(stream[off:]) < 16 {
			binary.BigEndian.PutUint16(stream[off:], block)
		}
	}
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
