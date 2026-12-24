package osifmeta

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/thetanil/osif/docrules"
	"github.com/thetanil/osif/internal/flacfile"
)

// AppID is the FLAC application ID "OSIF" (0x4F534946).
const AppID uint32 = 0x4F534946

// MaxDocumentSize is the capacity of one FLAC metadata block less the ID.
const MaxDocumentSize = docrules.MaxDocumentSize

// SupportedMajor is the major version of the specification this reader implements.
const SupportedMajor = 1

// DraftVersion is the draft version before major version 1. Its documents mean
// the same as version 1.0 documents but declare no features, and a version 1
// reader may read them (section 4, Versioning). This reader does.
const DraftVersion = "0.1.0"

// Info is what the header of an OSIF file says: the document and the audio
// format, without the audio.
type Info struct {
	Doc *Document
	// RawDoc is the document exactly as stored.
	RawDoc []byte
	// StreamInfo values.
	SampleRate    uint32
	Channels      int
	BitsPerSample int
	Frames        int64
	MD5           [16]byte
}

// ReadInfoFile is ReadInfo for the file at path.
func ReadInfoFile(path string) (*Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadInfo(f)
}

// ReadInfo reads and validates the header of an OSIF file and stops there, so
// its cost does not depend on the length of the audio. It makes every check
// osif.Read makes on the container and the document, including comparing the
// audio object with STREAMINFO. It does not decode the audio, so it cannot tell
// whether the audio is damaged or cut short; osif.Read does.
//
// Reads are buffered, so r may be left a few kilobytes past the end of the
// header. If r is a *bufio.Reader with a buffer of at least 4,096 bytes, it is
// left exactly at the first audio frame.
func ReadInfo(r io.Reader) (*Info, error) {
	a, raw, err := readHeader(bufio.NewReader(r))
	if err != nil {
		return nil, err
	}
	doc, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	// The audio object must match STREAMINFO, or its frame positions are
	// invalid; docrules compares them along with the other document rules.
	err = validate(doc, &docrules.StreamInfo{
		SampleRate:    a.SampleRate,
		Channels:      int(a.Channels),
		BitsPerSample: int(a.BitsPerSample),
		Frames:        a.Frames,
		MD5:           a.MD5,
	})
	if err != nil {
		return nil, err
	}
	info := &Info{
		Doc:           doc,
		RawDoc:        raw,
		SampleRate:    a.SampleRate,
		Channels:      int(a.Channels),
		BitsPerSample: int(a.BitsPerSample),
		Frames:        int64(a.Frames),
	}
	if _, err := hex.Decode(info.MD5[:], []byte(a.MD5)); err != nil {
		return nil, err
	}
	return info, nil
}

// readHeader reads the metadata blocks up to the first audio frame, and
// returns what STREAMINFO says and the document. It ignores the content of all
// other blocks, as section 3 requires.
func readHeader(r *bufio.Reader) (a Audio, doc []byte, err error) {
	fail := func(err error) (Audio, []byte, error) {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return Audio{}, nil, fmt.Errorf("not a native FLAC stream: %w", err)
	}
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return fail(err)
	}
	if string(hdr[:3]) == "ID3" {
		// Some tools put an ID3v2 tag before the stream. Its size is 7 bits
		// in each of the last 4 of 10 header bytes.
		var rest [6]byte
		if _, err := io.ReadFull(r, rest[:]); err != nil {
			return fail(err)
		}
		n := int(rest[2])<<21 | int(rest[3])<<14 | int(rest[4])<<7 | int(rest[5])
		if _, err := r.Discard(n); err != nil {
			return fail(err)
		}
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return fail(err)
		}
	}
	if string(hdr[:]) != flacfile.Magic {
		return fail(errors.New("missing fLaC marker"))
	}
	docs := 0
	for first, last := true, false; !last; first = false {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return fail(err)
		}
		typ := hdr[0] & 0x7f
		last = hdr[0]&0x80 != 0
		n := int(hdr[1])<<16 | int(hdr[2])<<8 | int(hdr[3])
		switch {
		case first != (typ == flacfile.StreamInfoBlock):
			return fail(errors.New("STREAMINFO must be the first metadata block, and the only one of its type"))
		case typ == 127:
			return fail(errors.New("invalid metadata block type 127"))
		case typ == flacfile.StreamInfoBlock, typ == flacfile.ApplicationBlock:
			data := make([]byte, n)
			if _, err := io.ReadFull(r, data); err != nil {
				return fail(err)
			}
			if first {
				if a, err = parseStreamInfo(data); err != nil {
					return fail(err)
				}
			} else if isOSIF(flacfile.Block{Type: typ, Data: data}) {
				docs++
				doc = data[4:]
			}
		default:
			if _, err := r.Discard(n); err != nil {
				return fail(err)
			}
		}
	}
	if err := checkAudio(a); err != nil {
		return Audio{}, nil, err
	}
	switch {
	case docs == 0:
		return Audio{}, nil, errors.New("no OSIF application block: not an OSIF file")
	case docs > 1:
		return Audio{}, nil, fmt.Errorf("file must contain exactly one OSIF application block, found %d", docs)
	}
	return a, doc, nil
}

// parseStreamInfo reads the body of a STREAMINFO block.
func parseStreamInfo(si []byte) (Audio, error) {
	if len(si) != 34 {
		return Audio{}, errors.New("STREAMINFO must be 34 bytes")
	}
	if lo, hi := binary.BigEndian.Uint16(si), binary.BigEndian.Uint16(si[2:]); lo < 16 || hi < 16 {
		return Audio{}, fmt.Errorf("STREAMINFO block sizes must be at least 16, got %d and %d", lo, hi)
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
	if a.SampleRate == 0 {
		return a, errors.New("STREAMINFO has a sample rate of 0")
	}
	return a, nil
}

// checkAudio checks the rules of section 3 for the audio of an OSIF file.
func checkAudio(a Audio) error {
	switch a.BitsPerSample {
	case 8, 16, 24:
	default:
		return fmt.Errorf("audio must be 8, 16 or 24 bits per sample, got %d", a.BitsPerSample)
	}
	if a.Channels != 1 && a.Channels != 2 {
		return fmt.Errorf("audio must have 1 or 2 channels, got %d", a.Channels)
	}
	if a.Frames == 0 {
		return errors.New("STREAMINFO must contain the total sample count")
	}
	if a.MD5 == noMD5 {
		return errors.New("STREAMINFO must contain a non-zero MD5 signature")
	}
	return nil
}

// noMD5 is the signature of a stream whose encoder did not write one.
const noMD5 = "00000000000000000000000000000000"

// ParseDocument decodes the JSON document and checks its format and version.
func ParseDocument(raw []byte) (*Document, error) {
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		return nil, errors.New("document must not start with a byte order mark")
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("document is not valid UTF-8")
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("document: %w", err)
	}
	if doc.Format != "OSIF" {
		return nil, fmt.Errorf(`document format must be "OSIF", got %q`, doc.Format)
	}
	major, err := majorVersion(doc.Version)
	if err != nil {
		return nil, err
	}
	if major != SupportedMajor && doc.Version != DraftVersion {
		return nil, fmt.Errorf("document version %s: major version %d is not implemented", doc.Version, major)
	}
	return &doc, nil
}

// majorVersion returns the major part of a semantic version.
func majorVersion(v string) (int, error) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) != 3 {
		return 0, fmt.Errorf("version %q is not a semantic version", v)
	}
	m, err := strconv.Atoi(parts[0])
	if err != nil || m < 0 {
		return 0, fmt.Errorf("version %q is not a semantic version", v)
	}
	return m, nil
}
