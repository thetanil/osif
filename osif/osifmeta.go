// Package osif reads and writes Open Sound Instrument Format files: a native
// FLAC stream carrying one JSON document in an APPLICATION metadata block with
// ID "OSIF". It implements the reader conformance class of section 11 of the
// specification.
//
// The document model, its validation and the functions that only touch a
// file's metadata are in package osifmeta, which includes no FLAC codec. They are
// available here under the same names.
package osif

import (
	"io"

	"github.com/thetanil/osif/osifmeta"
)

// See package osifmeta for these constants.
const (
	AppID           = osifmeta.AppID
	MaxDocumentSize = osifmeta.MaxDocumentSize
	SupportedMajor  = osifmeta.SupportedMajor
	DraftVersion    = osifmeta.DraftVersion
)

// The document model and the header of a file. See package osifmeta.
type (
	Document        = osifmeta.Document
	Audio           = osifmeta.Audio
	Region          = osifmeta.Region
	Root            = osifmeta.Root
	Loop            = osifmeta.Loop
	Instrument      = osifmeta.Instrument
	KeymapEntry     = osifmeta.KeymapEntry
	Voice           = osifmeta.Voice
	Tempo           = osifmeta.Tempo
	Modulator       = osifmeta.Modulator
	Point           = osifmeta.Point
	Sustain         = osifmeta.Sustain
	Filter          = osifmeta.Filter
	Tuning          = osifmeta.Tuning
	TimeValue       = osifmeta.TimeValue
	RateValue       = osifmeta.RateValue
	Info            = osifmeta.Info
	ValidationError = osifmeta.ValidationError
)

// ErrSkipped is osifmeta.ErrSkipped.
var ErrSkipped = osifmeta.ErrSkipped

// ReadInfo is osifmeta.ReadInfo.
func ReadInfo(r io.Reader) (*Info, error) { return osifmeta.ReadInfo(r) }

// ReadInfoFile is osifmeta.ReadInfoFile.
func ReadInfoFile(path string) (*Info, error) { return osifmeta.ReadInfoFile(path) }

// ParseDocument is osifmeta.ParseDocument.
func ParseDocument(raw []byte) (*Document, error) { return osifmeta.ParseDocument(raw) }

// Validate is osifmeta.Validate.
func Validate(doc *Document) error { return osifmeta.Validate(doc) }

// StreamInfoAudio is osifmeta.StreamInfoAudio.
func StreamInfoAudio(data []byte) (Audio, error) { return osifmeta.StreamInfoAudio(data) }

// Embed is osifmeta.Embed.
func Embed(data []byte, doc []byte) ([]byte, error) { return osifmeta.Embed(data, doc) }

// KeyHz12TET is osifmeta.KeyHz12TET.
func KeyHz12TET(key int, cents float64) float64 { return osifmeta.KeyHz12TET(key, cents) }

// UnipolarTarget is osifmeta.UnipolarTarget.
func UnipolarTarget(target string) bool { return osifmeta.UnipolarTarget(target) }
