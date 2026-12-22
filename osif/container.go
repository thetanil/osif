package osif

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/meta"
	"github.com/thetanil/osif/docrules"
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
	stream, info, err := readHeader(r)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	f := &File{
		Doc:           info.Doc,
		RawDoc:        info.RawDoc,
		SampleRate:    info.SampleRate,
		Channels:      info.Channels,
		BitsPerSample: info.BitsPerSample,
		Frames:        info.Frames,
		MD5:           info.MD5,
	}
	if err := decodeAudio(stream, f); err != nil {
		return nil, err
	}
	return f, nil
}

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
// Read makes on the container and the document, including comparing the audio
// object with STREAMINFO. It does not decode the audio, so it cannot tell
// whether the audio is damaged or cut short; Read does. Reads are buffered, so
// r may be left a few kilobytes past the end of the header.
func ReadInfo(r io.Reader) (*Info, error) {
	_, info, err := readHeader(r)
	return info, err
}

// readHeader reads the metadata blocks and validates the document. The
// returned stream is positioned at the first audio frame.
func readHeader(r io.Reader) (*flac.Stream, *Info, error) {
	stream, err := flac.Parse(r)
	if err != nil {
		return nil, nil, fmt.Errorf("not a native FLAC stream: %w", err)
	}
	si := stream.Info
	info := &Info{
		SampleRate:    si.SampleRate,
		Channels:      int(si.NChannels),
		BitsPerSample: int(si.BitsPerSample),
		Frames:        int64(si.NSamples),
		MD5:           si.MD5sum,
	}
	if err := checkStreamInfo(info); err != nil {
		return nil, nil, err
	}
	if info.RawDoc, err = findDocument(stream.Blocks); err != nil {
		return nil, nil, err
	}
	if info.Doc, err = ParseDocument(info.RawDoc); err != nil {
		return nil, nil, err
	}
	// The audio object must match STREAMINFO, or its frame positions are
	// invalid; docrules compares them along with the other document rules.
	err = validate(info.Doc, &docrules.StreamInfo{
		SampleRate:    info.SampleRate,
		Channels:      info.Channels,
		BitsPerSample: info.BitsPerSample,
		Frames:        uint64(info.Frames),
		MD5:           hex.EncodeToString(info.MD5[:]),
	})
	if err != nil {
		return nil, nil, err
	}
	return stream, info, nil
}

func checkStreamInfo(f *Info) error {
	switch f.BitsPerSample {
	case 8, 16, 24:
	default:
		return fmt.Errorf("audio must be 8, 16 or 24 bits per sample, got %d", f.BitsPerSample)
	}
	if f.Channels != 1 && f.Channels != 2 {
		return fmt.Errorf("audio must have 1 or 2 channels, got %d", f.Channels)
	}
	if f.Frames == 0 {
		return errors.New("STREAMINFO must contain the total sample count")
	}
	if f.MD5 == [16]byte{} {
		return errors.New("STREAMINFO must contain a non-zero MD5 signature")
	}
	return nil
}

func findDocument(blocks []*meta.Block) ([]byte, error) {
	var doc []byte
	n := 0
	for _, b := range blocks {
		app, ok := b.Body.(*meta.Application)
		if !ok || app.ID != AppID {
			continue
		}
		n++
		doc = app.Data
	}
	switch {
	case n == 0:
		return nil, errors.New("no OSIF application block: not an OSIF file")
	case n > 1:
		return nil, fmt.Errorf("file must contain exactly one OSIF application block, found %d", n)
	}
	if len(doc) > MaxDocumentSize {
		return nil, fmt.Errorf("document is %d bytes, more than %d", len(doc), MaxDocumentSize)
	}
	return doc, nil
}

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

func decodeAudio(stream *flac.Stream, f *File) error {
	f.Samples = make([][]int32, f.Channels)
	for ch := range f.Samples {
		f.Samples[ch] = make([]int32, 0, f.Frames)
	}
	sum := md5.New()
	for {
		fr, err := stream.ParseNext()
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
