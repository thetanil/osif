# Conformance test vectors

These are the test vectors of section 11 of the specification. Each one is the control values the Go reference renderer produced for a file, an instrument and a list of notes, written with `osif-render -trace`. Another implementation renders the same inputs, samples the same values, and compares.

The vectors cover what section 11 makes normative and the renderer implements: the frequency resolved for each key, region and loop boundaries in frames, the value of every modulator and of every target after combination at a fixed control rate, and random values from the generator of section 9.7. Export output is not covered yet, because there is no reference exporter.

## Layout

| Path | Contents |
| --- | --- |
| [cases.json](cases.json) | Every case: its input file, instrument, tempo, output sample rate, control rate and notes |
| [expected/](expected/) | One file per case, `<name>.json`, with the expected trace |
| [rng.json](rng.json) | Generator vectors: the first 8 outputs of `step` after `init`, for 12 inputs |
| [sources/](sources/) | `synth.json`, a document with one instrument per feature, and `synth.osif.flac`, the file made from it |
| [gen/](gen/) | The program that rebuilds `synth.osif.flac` and writes every vector |

Cases also use the files in [../examples/](../examples/) with their notes files.

## Cases

Each instrument lists the features it uses in `requires` (section 4 of the specification). A core player, which implements none, can check itself against `mono`, `core-envelopes`, `core-keymap`, `example-saw-cycle` and `example-break`, which plays the core instrument `break`. Every other case needs at least one feature, mostly `osif.polyphony`, because its notes overlap.

| Case | Checks |
| --- | --- |
| `points-sustain` | Sustain point, release after and before the sustain point, fadeout, velocity scaling of volume |
| `points-sustain-48k` | The same notes rendered at 48 kHz and traced at 200 Hz |
| `points-sustain-pair` | A sustain pair `[2, 2]` is a sustain point: the `points-sustain` notes give the same values as the index `2` |
| `points-loops` | A sustain loop on volume with partial depth, and a loop on pan that runs before and after note-off |
| `points-beats` | Point times in beats at the instrument's reference tempo, 90 BPM |
| `points-beats-tempo` | The same notes with the tempo given as 150 BPM, which overrides the reference tempo |
| `ahd` | AHD envelopes on volume and pan; without a release stage a voice ends at note-off |
| `adsr` | ADSR released during attack, during decay and at sustain, on a ping-pong region with a root key and cents |
| `lfo-sine` | Sine LFO with a starting phase and fade-in, retriggered by each note |
| `lfo-triangle-free` | Free triangle LFO: overlapping voices share the transport's phase |
| `lfo-square-once` | Square LFO that runs one cycle from its phase and then holds |
| `lfo-ramps` | Ramp-up LFO with a rate of half a beat at the reference tempo, 140 BPM, summed with a second pitch LFO in Hz |
| `lfo-ramps-tempo` | The same note at 100 BPM |
| `lfo-rampdown` | Ramp-down LFO, once, starting at phase 0.5, with a rate of one beat at 120 BPM |
| `lfo-random` | Random-shape LFO: each note-on seeds its own generator; the unmapped key 20 still takes noteIndex 2, and notes that start together are numbered in input order |
| `lfo-random-free` | Free random-shape LFO with noteIndex 0, drawn from transport time |
| `keymap` | Unpitched, one-shot, reversed, forward loop, ping-pong loop and a one-frame loop, each on its own key range |
| `voices` | Four overlapping notes on a two-voice limit: each new voice cuts the oldest, which fades out over 5 ms |
| `mono` | A one-voice limit: each note cuts the last, which fades out over 5 ms |
| `above-core` | A 24 dB low-pass filter with an envelope on cutoff, velocity tracking on pan, a random volume offset, and a tremolo whose depth tracks the key through `mod.amount` |
| `core-envelopes` | Core only: a looping point envelope and an ADSR combined on volume, an AHD on pan, instrument volume and pan, partial velocity depth, fadeout, and one retriggered sine vibrato in beats with a fade-in |
| `core-keymap` | Core only: the region kinds of `keymap` with the default voice limit of 1 |
| `example-tone` | The tone example with its notes file |
| `example-glass-keys` | The glass-keys example with its notes file |
| `example-break` | The break example with its notes file |
| `example-saw-cycle` | The saw-cycle example with its notes file |

## Inputs

A case in `cases.json` has these fields. Paths are relative to this folder.

| Field | Definition |
| --- | --- |
| `name` | The case name, and the name of its file in `expected/` |
| `file` | The OSIF file |
| `instrument` | The instrument `id`. Absent means the file's first instrument |
| `tempo` | Tempo in BPM. Absent means the instrument's `referenceTempo`, else 125 |
| `sampleRate` | The output sample rate in Hz |
| `controlRate` | The rate at which control values are sampled, in Hz |
| `notes` | Notes as `{"key", "velocity", "start", "duration"}`, with times as time values. `velocity` defaults to 1 and `duration` to one beat |
| `notesFile` | A file of more notes in the same form, played after `notes` |

## Expected output

An expected file holds `case`, `ignored` and `trace`.

`ignored` lists the features the reference renderer reports and does not render, each as a JSON Pointer with a reason. The renderer is a full player of version 1.0, so it is always empty.

`trace` holds the instrument, the tempo, the control rate, and one entry per voice in order of note-on:

| Field | Definition |
| --- | --- |
| `noteIndex` | The note's `noteIndex` (section 9.7). Note-ons are numbered from 1 in order of start time, ties in input order, and an unmapped key takes a number but starts no voice |
| `key`, `velocity` | The note |
| `start` | Note-on time in seconds |
| `noteOff` | Seconds from note-on to note-off. Absent when the voice ended or was cut first, and on one-shot regions |
| `region`, `frames`, `loop`, `sustainLoop`, `reverse` | The region played, its `[start, end]` in file frames, its loop and sustain loop `[start, end]` in region frames, and whether it is reversed |
| `keyHz`, `rootHz`, `ratio` | The key's frequency under the instrument's `tuning`, or in 12-TET with A4 = 440 Hz when it has none, the region's root frequency, and the playback ratio before pitch modulation. An unpitched region has a ratio of 1 |
| `modulators` | The `id` of every modulator the voice evaluates, in document order |
| `points` | Control values at each tick |

Each point has `t`, seconds after note-on, `mods`, the value v of each listed modulator, and `volume`, `pan` and `pitch`, the targets after combination (section 9.2). `volume` includes the instrument volume, region gain, velocity factor and fadeout; `pan` is clamped to -1..+1; `pitch` is in cents. When the instrument has a filter that is not `off`, each point also has `cutoff`, in Hz, and `resonance`, clamped to 0..1.

## Timing

Times are quantised to output samples, so an implementation must use the same rules to land on the same instants:

- A note starts at output sample round(start × sampleRate) and ends at round((start + duration) × sampleRate).
- Tick n of a voice is at the voice's first sample plus round(n × sampleRate / controlRate), and `t` is that offset divided by sampleRate. Every case uses a control rate that divides its sample rate.
- A voice is traced while it sounds. The last tick is the last one before it ends: at note-off without a release stage, when a volume envelope finishes at zero, when its fadeout ends, at the end of an unlooped region, or when a voice limit cuts it.

The renderer's choices where the draft leaves room are listed in the [top-level README](../README.md#what-it-renders). The vectors follow them.

## Comparing

Compare strings, integers and booleans exactly. Compare numbers with an absolute tolerance: the Go test uses 1e-9, and 1e-6 is a reasonable bound for an implementation in another language. A point counts only when the implementation has the same number of voices and ticks.

## Running and regenerating

```sh
go test ./conformance        # render every case and compare it with its vector
go run ./conformance/gen     # rebuild sources/synth.osif.flac and rewrite every vector
```

Regenerate after a change to the renderer or to `cases.json`, and review the diff of `expected/` before committing it: a changed vector is a changed normative value. The test also fails when `synth.osif.flac` no longer matches `synth.json`, or when a vector has no case.
