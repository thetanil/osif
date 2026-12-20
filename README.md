# osif
Open Sound Instrument Format (OSIF)

The specification is [open_sound_instrument_format_osif_draft_spec_v0.1.md](open_sound_instrument_format_osif_draft_spec_v0.1.md), and the JSON Schema for its document model is in [schema/](schema/).

## Examples

Each folder in [examples/](examples/) holds an OSIF file, its document as JSON, and a notes file for the renderer. Appendix A of the specification walks through the first three.

| Example | Shows |
| --- | --- |
| [glass-keys](examples/glass-keys/) | A complete document: two looped notes with every top-level field (A.1) |
| [break](examples/break/) | A drum break sliced one region per key, a second instrument sharing the slices, and a reversed slice (A.2) |
| [saw-cycle](examples/saw-cycle/) | A single-cycle waveform with its root at sample rate divided by cycle length (A.3) |
| [tone](examples/tone/) | A test tone used by the renderer's tests |

## Reference renderer

This repository holds the Go reference renderer of section 11. It reads an OSIF file (a native FLAC stream with the document in an `OSIF` application block), checks it as a conforming reader, plays a list of notes on one instrument, and writes a WAV file. Its audio is informative; the control values it can write with `-trace` are the values section 11 makes normative.

Requires Go 1.24 or later.

```sh
# Look inside a file
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -info

# Render notes given on the command line, as key[:velocity[:start[:duration]]] with times in beats
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -instrument lead \
    -note 60:1:0:2 -note 64:1:1:2 -note 67:1:2:2 -tempo 120 -o out.wav

# Render a notes file, write 24-bit 48 kHz, and dump control values at 100 Hz
go run ./cmd/osif-render -i examples/tone/tone.osif.flac -notes examples/tone/notes.json \
    -rate 48000 -bits 24 -trace trace.json -o out.wav

# Make an OSIF file from FLAC or WAV audio and a JSON document
go run ./cmd/osif-pack -audio my.wav -doc my.json -o my.osif.flac

# Check the rules the JSON Schema cannot express, in an OSIF file or a bare document
go run ./cmd/osif-validate my.osif.flac my.json
```

`osif-pack` fills in the document's `audio` object from the audio, so the integrity fields always match.

`osif-validate` complements the schema: run both to check a document fully. It reports every problem with a JSON Pointer, and any problem rejects the whole file (exit status 1). Given an OSIF file, it also compares the `audio` object with STREAMINFO. `-implements` checks each instrument's `requires` against the extension keys a reader supports.

### Layout

| Package | Contents |
| --- | --- |
| `osif` | Container and document reading, integrity checks, validation, embedding a document in FLAC |
| `render` | Voices, loops, modulators and mixing |
| `rng` | The xoshiro128\*\* generator of section 9.7, checked against its test vectors |
| `wav` | WAV reading and writing |
| `docrules` | The document rules JSON Schema cannot express (listed in [schema/README.md](schema/README.md)), and SPDX expression checking |
| `cmd/osif-render`, `cmd/osif-pack`, `cmd/osif-validate` | Command-line tools |

### What it renders

The renderer implements the core of section 1. Features above the core are not rendered, and each one is reported as a JSON Pointer on stderr.

| Rendered | Reported and skipped |
| --- | --- |
| Forward and reversed regions, forward and ping-pong loops | Region `sustainLoop` |
| Keymap, region `gain` and `pan`, one-shot and unpitched regions, `root` in Hz or key and cents | `tuning` (keys use 12-TET, A4 = 440 Hz) |
| `points`, `ahd` and `adsr` envelopes on volume and pan, with `sustain` and `loop` markers on `points` | `filter` and every cutoff or resonance modulator |
| One `lfo` on pitch, all shapes and triggers, `fadeIn`, rates in Hz or beats | Envelopes on pitch, `tracking`, `random`, `mod.*`, LFOs on volume, pan and other targets, a second pitch LFO |
| `fadeout`, velocity scaling of volume (`velocityAmount`), voice limits (any `maxVoices`, not only 1) | |

Implementation choices where the draft leaves room:

- Resampling is linear interpolation. Pan is a balance law with unity gain at centre. Output is always stereo.
- Tempo comes from `-tempo`, then the instrument's `referenceTempo`, then 125 BPM (the export default of section 10.3).
- A `points` envelope counts as having a release stage when it has a `sustain` marker, and an `adsr` always has one; an `ahd` never does. Without a volume envelope with a release stage, and without `fadeout`, a voice ends at note-off (section 7).
- An `adsr` released before it reaches its sustain level falls to 0 from the value it had at note-off, over the full `release` time.
- On a one-shot region, point envelope `sustain` markers are ignored, so the envelope runs to its end, and an `adsr` holds at its sustain level (section 5).
- An unmapped key starts no voice and cuts nothing, but still counts as a note-on for `noteIndex`.
- A `random`-shape LFO draws a new value every 1/rate seconds from note-on (from transport time 0 when `free`), independent of `phase`.
- Any invalid document is rejected as a whole.
