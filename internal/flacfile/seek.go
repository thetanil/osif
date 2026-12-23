package flacfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"sort"
)

// SeekPoint is the position of one FLAC frame, as a seek table records it.
type SeekPoint struct {
	Sample uint64 // number of the frame's first sample
	Offset uint64 // bytes from the first frame's header to this one's
	Size   uint16 // samples in the frame
}

const seekPointSize = 18

// ParseSeekTable reads the points in the body of a SEEKTABLE block.
func ParseSeekTable(b []byte) []SeekPoint {
	var pts []SeekPoint
	for ; len(b) >= seekPointSize; b = b[seekPointSize:] {
		pts = append(pts, SeekPoint{
			Sample: binary.BigEndian.Uint64(b),
			Offset: binary.BigEndian.Uint64(b[8:]),
			Size:   binary.BigEndian.Uint16(b[16:]),
		})
	}
	return pts
}

// SeekTable returns the body of a SEEKTABLE block with a point at the FLAC
// frame that holds each sample in at, and the points of old that match a frame.
// Points are in order and none is repeated. The samples must lie within the
// audio, and frames must not be empty.
func SeekTable(frames []SeekPoint, at []uint64, old []SeekPoint) []byte {
	// find returns the index of the frame that holds sample.
	find := func(sample uint64) int {
		return sort.Search(len(frames), func(i int) bool { return frames[i].Sample > sample }) - 1
	}
	var use []int
	for _, sample := range at {
		use = append(use, find(sample))
	}
	for _, p := range old {
		if i := find(p.Sample); frames[i] == p {
			use = append(use, i)
		}
	}
	slices.Sort(use)
	var b []byte
	for _, i := range slices.Compact(use) {
		b = binary.BigEndian.AppendUint64(b, frames[i].Sample)
		b = binary.BigEndian.AppendUint64(b, frames[i].Offset)
		b = binary.BigEndian.AppendUint16(b, frames[i].Size)
	}
	return b
}

// ScanFrames finds every FLAC frame in audio, which must hold exactly total
// samples per channel. It does not decode them: a frame ends where its CRC-16
// comes out right and either the stream ends or a header follows with a valid
// CRC-8 and the next number in sequence. A stream with a damaged frame is
// therefore an error.
func ScanFrames(audio []byte, total uint64) ([]SeekPoint, error) {
	var frames []SeekPoint
	var sample uint64
	var variable bool
	for pos := 0; pos < len(audio); {
		h, ok := parseFrameHeader(audio[pos:])
		if len(frames) == 0 {
			variable = h.variable
		}
		// want is the number a frame's header must carry.
		want := func(index int, sample uint64) uint64 {
			if variable {
				return sample
			}
			return uint64(index)
		}
		if !ok || h.variable != variable || h.num != want(len(frames), sample) {
			return nil, fmt.Errorf("FLAC audio: no valid frame at byte %d of the audio, for sample %d", pos, sample)
		}
		frames = append(frames, SeekPoint{Sample: sample, Offset: uint64(pos), Size: h.blockSize})
		sample += uint64(h.blockSize)

		end := -1
		var crc uint16
		for i := pos; i < len(audio); i++ {
			// The CRC of a frame including its stored CRC is zero.
			crc = crc<<8 ^ crc16Table[byte(crc>>8)^audio[i]]
			if crc != 0 || i+1 < pos+h.length+2 {
				continue
			}
			if i+1 == len(audio) {
				end = i + 1
				break
			}
			next, ok := parseFrameHeader(audio[i+1:])
			if ok && next.variable == variable && next.num == want(len(frames), sample) {
				end = i + 1
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("FLAC audio: the frame at byte %d of the audio, for sample %d, is damaged or cut short", pos, frames[len(frames)-1].Sample)
		}
		pos = end
	}
	if len(frames) == 0 {
		return nil, errors.New("FLAC stream has no audio frames")
	}
	if sample != total {
		return nil, fmt.Errorf("FLAC audio has %d samples per channel, STREAMINFO says %d", sample, total)
	}
	return frames, nil
}

type frameHeader struct {
	variable  bool   // the stream has variable block sizes
	num       uint64 // the frame's first sample if variable, else its index
	blockSize uint16 // samples per channel
	length    int    // bytes in the header, with its CRC-8
}

// parseFrameHeader reads the FLAC frame header at the start of b (RFC 9639,
// section 9.1), and reports whether there is a valid one.
func parseFrameHeader(b []byte) (frameHeader, bool) {
	var h frameHeader
	if len(b) < 6 || b[0] != 0xFF || b[1]&0xFE != 0xF8 || b[3]&1 != 0 {
		return h, false
	}
	h.variable = b[1]&1 != 0
	sizeCode, rateCode := b[2]>>4, b[2]&0xF
	if sizeCode == 0 || rateCode == 15 || b[3]>>4 > 10 {
		return h, false
	}

	// The number is coded as in UTF-8, extended to 7 bytes: the count of
	// leading ones in the first byte is the count of bytes.
	n := 0
	for n < 8 && b[4]&(0x80>>n) != 0 {
		n++
	}
	if n == 1 || n == 8 {
		return h, false
	}
	h.num = uint64(b[4] & (0xFF >> (n + 1)))
	pos := 5
	for ; n > 1; n-- {
		if pos >= len(b) || b[pos]&0xC0 != 0x80 {
			return h, false
		}
		h.num = h.num<<6 | uint64(b[pos]&0x3F)
		pos++
	}

	sizeBytes, rateBytes := 0, 0
	switch sizeCode {
	case 6:
		sizeBytes = 1
	case 7:
		sizeBytes = 2
	}
	switch rateCode {
	case 12:
		rateBytes = 1
	case 13, 14:
		rateBytes = 2
	}
	h.length = pos + sizeBytes + rateBytes + 1
	if h.length > len(b) {
		return h, false
	}
	size := 0
	switch {
	case sizeCode == 1:
		size = 192
	case sizeCode <= 5:
		size = 144 << sizeCode
	case sizeCode == 6:
		size = int(b[pos]) + 1
	case sizeCode == 7:
		size = int(binary.BigEndian.Uint16(b[pos:])) + 1
	default:
		size = 1 << sizeCode
	}
	if size > 65535 { // not allowed by the RFC
		return h, false
	}
	h.blockSize = uint16(size)

	var crc byte
	for _, x := range b[:h.length] {
		crc = crc8Table[crc^x]
	}
	return h, crc == 0
}

// The CRCs of FLAC frames: polynomials x^8+x^2+x+1 and x^16+x^15+x^2+1, most
// significant bit first, starting at zero.
var crc8Table, crc16Table = func() (t8 [256]byte, t16 [256]uint16) {
	for i := range 256 {
		c8, c16 := byte(i), uint16(i)<<8
		for range 8 {
			hi8, hi16 := c8>>7, c16>>15
			c8 = c8<<1 ^ hi8*0x07
			c16 = c16<<1 ^ hi16*0x8005
		}
		t8[i], t16[i] = c8, c16
	}
	return t8, t16
}()
