// Package flacfile takes apart and puts together native FLAC streams: metadata
// blocks, seek tables and the positions of audio frames. It decodes no audio.
package flacfile

import (
	"bytes"
	"errors"
	"fmt"
)

// Magic starts every native FLAC stream.
const Magic = "fLaC"

// Block types from the FLAC format.
const (
	StreamInfoBlock  = 0
	PaddingBlock     = 1
	ApplicationBlock = 2
	SeekTableBlock   = 3
)

// MaxBlockSize is the most data a FLAC metadata block can hold.
const MaxBlockSize = 1<<24 - 1

// Block is one metadata block, without its header.
type Block struct {
	Type byte
	Data []byte
}

// Split separates a native FLAC stream into its metadata blocks and the
// audio frames that follow them.
func Split(data []byte) ([]Block, []byte, error) {
	if len(data) < 4 || string(data[:4]) != Magic {
		return nil, nil, errors.New("not a native FLAC stream (missing fLaC marker)")
	}
	var blocks []Block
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
		blocks = append(blocks, Block{Type: hdr & 0x7f, Data: data[pos : pos+n]})
		pos += n
		if hdr&0x80 != 0 {
			break
		}
	}
	if len(blocks) == 0 || blocks[0].Type != StreamInfoBlock {
		return nil, nil, errors.New("first FLAC metadata block must be STREAMINFO")
	}
	return blocks, data[pos:], nil
}

// Join is the reverse of Split.
func Join(blocks []Block, audio []byte) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(Magic)
	for i, b := range blocks {
		n := len(b.Data)
		if n > MaxBlockSize {
			return nil, fmt.Errorf("FLAC metadata block of type %d is %d bytes, more than %d", b.Type, n, MaxBlockSize)
		}
		hdr := b.Type
		if i == len(blocks)-1 {
			hdr |= 0x80
		}
		buf.Write([]byte{hdr, byte(n >> 16), byte(n >> 8), byte(n)})
		buf.Write(b.Data)
	}
	buf.Write(audio)
	return buf.Bytes(), nil
}
