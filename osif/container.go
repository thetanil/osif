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
)

// AppID is the FLAC application ID "OSIF" (0x4F534946).
const AppID uint32 = 0x4F534946

// MaxDocumentSize is the capacity of one FLAC metadata block less the ID.
const MaxDocumentSize = 16777211

// SupportedMajor is the major version of the specification this reader implements.
const SupportedMajor = 0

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
	stream, err := flac.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("not a native FLAC stream: %w", err)
	}
	defer stream.Close()

	info := stream.Info
	f := &File{
		SampleRate:    info.SampleRate,
		Channels:      int(info.NChannels),
		BitsPerSample: int(info.BitsPerSample),
		Frames:        int64(info.NSamples),
		MD5:           info.MD5sum,
	}
	if err := checkStreamInfo(f); err != nil {
		return nil, err
	}

	raw, err := findDocument(stream.Blocks)
	if err != nil {
		return nil, err
	}
	f.RawDoc = raw
	doc, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	f.Doc = doc
	if err := checkIntegrity(doc, f); err != nil {
		return nil, err
	}

	if err := decodeAudio(stream, f); err != nil {
		return nil, err
	}
	if err := Validate(doc); err != nil {
		return nil, err
	}
	return f, nil
}

func checkStreamInfo(f *File) error {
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
	if major != SupportedMajor {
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

func checkIntegrity(doc *Document, f *File) error {
	a := doc.Audio
	var errs []string
	if a.SampleRate != f.SampleRate {
		errs = append(errs, fmt.Sprintf("sampleRate %d, STREAMINFO %d", a.SampleRate, f.SampleRate))
	}
	if int(a.Channels) != f.Channels {
		errs = append(errs, fmt.Sprintf("channels %d, STREAMINFO %d", a.Channels, f.Channels))
	}
	if int(a.BitsPerSample) != f.BitsPerSample {
		errs = append(errs, fmt.Sprintf("bitsPerSample %d, STREAMINFO %d", a.BitsPerSample, f.BitsPerSample))
	}
	if int64(a.Frames) != f.Frames {
		errs = append(errs, fmt.Sprintf("frames %d, STREAMINFO %d", a.Frames, f.Frames))
	}
	if !strings.EqualFold(a.MD5, hex.EncodeToString(f.MD5[:])) {
		errs = append(errs, fmt.Sprintf("md5 %s, STREAMINFO %x", a.MD5, f.MD5))
	}
	if len(errs) > 0 {
		return fmt.Errorf("audio does not match the document, so its frame positions are invalid: %s", strings.Join(errs, "; "))
	}
	return nil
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
