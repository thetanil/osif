// Package osif reads and writes Open Sound Instrument Format files: a native
// FLAC stream carrying one JSON document in an APPLICATION metadata block with
// ID "OSIF". It implements the reader conformance class of section 11 of the
// specification.
//
// The document model, its validation and the functions that only touch a
// file's metadata are in package format, which includes no FLAC codec. They are
// available here under the same names.
package osif

import (
	"io"

	"github.com/thetanil/osif/format"
)

// See package format for these constants.
const (
	AppID           = format.AppID
	MaxDocumentSize = format.MaxDocumentSize
	SupportedMajor  = format.SupportedMajor
	DraftVersion    = format.DraftVersion
)

// The document model and the header of a file. See package format.
type (
	Document        = format.Document
	Audio           = format.Audio
	Region          = format.Region
	Root            = format.Root
	Loop            = format.Loop
	Instrument      = format.Instrument
	KeymapEntry     = format.KeymapEntry
	Voice           = format.Voice
	Tempo           = format.Tempo
	Modulator       = format.Modulator
	Point           = format.Point
	Sustain         = format.Sustain
	Filter          = format.Filter
	Tuning          = format.Tuning
	TimeValue       = format.TimeValue
	RateValue       = format.RateValue
	Info            = format.Info
	ValidationError = format.ValidationError
)

// ErrSkipped is format.ErrSkipped.
var ErrSkipped = format.ErrSkipped

// ReadInfo is format.ReadInfo.
func ReadInfo(r io.Reader) (*Info, error) { return format.ReadInfo(r) }

// ReadInfoFile is format.ReadInfoFile.
func ReadInfoFile(path string) (*Info, error) { return format.ReadInfoFile(path) }

// ParseDocument is format.ParseDocument.
func ParseDocument(raw []byte) (*Document, error) { return format.ParseDocument(raw) }

// Validate is format.Validate.
func Validate(doc *Document) error { return format.Validate(doc) }

// StreamInfoAudio is format.StreamInfoAudio.
func StreamInfoAudio(data []byte) (Audio, error) { return format.StreamInfoAudio(data) }

// Embed is format.Embed.
func Embed(data []byte, doc []byte) ([]byte, error) { return format.Embed(data, doc) }

// KeyHz12TET is format.KeyHz12TET.
func KeyHz12TET(key int, cents float64) float64 { return format.KeyHz12TET(key, cents) }

// UnipolarTarget is format.UnipolarTarget.
func UnipolarTarget(target string) bool { return format.UnipolarTarget(target) }
