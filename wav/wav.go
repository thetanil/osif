// Package wav reads and writes integer PCM WAV files.
package wav

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// Write writes float frames, one slice per channel with values in [-1, 1], as
// integer PCM of 16 or 24 bits. Values outside the range are clipped, and the
// number of clipped samples is returned.
func Write(w io.Writer, channels [][]float64, sampleRate int, bits int) (clipped int, err error) {
	if bits != 16 && bits != 24 {
		return 0, fmt.Errorf("bits must be 16 or 24, got %d", bits)
	}
	nch := len(channels)
	if nch == 0 {
		return 0, errors.New("no channels")
	}
	n := len(channels[0])
	bytesPer := bits / 8
	dataLen := n * nch * bytesPer
	bw := bufio.NewWriter(w)
	le := binary.LittleEndian
	hdr := make([]byte, 44)
	copy(hdr[0:], "RIFF")
	le.PutUint32(hdr[4:], uint32(36+dataLen))
	copy(hdr[8:], "WAVEfmt ")
	le.PutUint32(hdr[16:], 16)
	le.PutUint16(hdr[20:], 1) // PCM
	le.PutUint16(hdr[22:], uint16(nch))
	le.PutUint32(hdr[24:], uint32(sampleRate))
	le.PutUint32(hdr[28:], uint32(sampleRate*nch*bytesPer))
	le.PutUint16(hdr[32:], uint16(nch*bytesPer))
	le.PutUint16(hdr[34:], uint16(bits))
	copy(hdr[36:], "data")
	le.PutUint32(hdr[40:], uint32(dataLen))
	if _, err := bw.Write(hdr); err != nil {
		return 0, err
	}
	full := float64(int64(1) << (bits - 1))
	buf := make([]byte, 3)
	for i := 0; i < n; i++ {
		for ch := 0; ch < nch; ch++ {
			v := math.Round(channels[ch][i] * full)
			if v > full-1 {
				v, clipped = full-1, clipped+1
			} else if v < -full {
				v, clipped = -full, clipped+1
			}
			s := int32(v)
			buf[0], buf[1], buf[2] = byte(s), byte(s>>8), byte(s>>16)
			if _, err := bw.Write(buf[:bytesPer]); err != nil {
				return clipped, err
			}
		}
	}
	return clipped, bw.Flush()
}

// PCM is decoded integer audio.
type PCM struct {
	SampleRate    int
	BitsPerSample int
	// Samples holds one slice per channel. 8-bit WAV data, which is unsigned,
	// is converted to signed.
	Samples [][]int32
}

// Read reads an integer PCM WAV file of 8, 16 or 24 bits.
func Read(r io.Reader) (*PCM, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("not a RIFF WAVE file")
	}
	le := binary.LittleEndian
	var p PCM
	var nch, format int
	var payload []byte
	for pos := 12; pos+8 <= len(data); {
		id := string(data[pos : pos+4])
		size := int(le.Uint32(data[pos+4:]))
		body := data[pos+8 : min(pos+8+size, len(data))]
		switch id {
		case "fmt ":
			if len(body) < 16 {
				return nil, errors.New("short fmt chunk")
			}
			format = int(le.Uint16(body[0:]))
			nch = int(le.Uint16(body[2:]))
			p.SampleRate = int(le.Uint32(body[4:]))
			p.BitsPerSample = int(le.Uint16(body[14:]))
			if format == 0xFFFE && len(body) >= 26 {
				format = int(le.Uint16(body[24:]))
			}
		case "data":
			payload = body
		}
		pos += 8 + size + size%2
	}
	if format != 1 {
		return nil, fmt.Errorf("WAV must be integer PCM, got format %d", format)
	}
	if payload == nil || nch == 0 {
		return nil, errors.New("WAV has no fmt or data chunk")
	}
	bytesPer := p.BitsPerSample / 8
	switch p.BitsPerSample {
	case 8, 16, 24:
	default:
		return nil, fmt.Errorf("WAV must be 8, 16 or 24 bits, got %d", p.BitsPerSample)
	}
	n := len(payload) / (bytesPer * nch)
	p.Samples = make([][]int32, nch)
	for ch := range p.Samples {
		p.Samples[ch] = make([]int32, n)
	}
	for i := 0; i < n; i++ {
		for ch := 0; ch < nch; ch++ {
			b := payload[(i*nch+ch)*bytesPer:]
			var s int32
			switch bytesPer {
			case 1:
				s = int32(b[0]) - 128
			case 2:
				s = int32(int16(le.Uint16(b)))
			case 3:
				s = int32(b[0]) | int32(b[1])<<8 | int32(int8(b[2]))<<16
			}
			p.Samples[ch][i] = s
		}
	}
	return &p, nil
}
