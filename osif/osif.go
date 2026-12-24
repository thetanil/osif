// Package osif reads and writes Open Sound Instrument Format files with their
// audio: a native FLAC stream carrying one JSON document in an APPLICATION
// metadata block with the ID "OSIF".
//
// Read decodes a file and checks it as the reader conformance class of the
// specification requires (section 11). Pack makes a file from audio and a
// document.
//
// The document model, its validation and everything that touches only a
// file's metadata are in package osifmeta, which builds no FLAC codec into a
// program. A program that lists or edits files without playing them needs
// only that package.
package osif
