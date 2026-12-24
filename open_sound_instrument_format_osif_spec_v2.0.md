# Open Sound Instrument Format (OSIF): specification 2.0.0

Dec 24, 2026 · Theta Nil

## 1. Status and scope

This is version 2.0.0 of an open interchange format for sample-based instruments. A file is an ordinary FLAC audio file that also carries one JSON document, and that document describes one or more instruments that play regions of the audio.

Version 2.0.0 corrects two names of version 1 and changes nothing else: no rule, no default, and nothing about how an instrument plays.

| Version 1 | Version 2 | Why |
| --- | --- | --- |
| `voice.fadeout` | `voice.fadeOut` | Every other field made of two words is written with a capital, as `fadeIn`, `oneShot` and `sustainLoop` are. |
| `"source": "note"` on a `tracking` modulator | `"source": "key"` | The value is the key number. This specification calls it a key everywhere else, as in `keymap`, `keys` and `root.key`. |

A name is part of the format, so the change needs a new major version: a reader of version 1 rejects a version 2 document (section 4). A document of version 1 becomes a document of version 2 by making these two replacements and setting `version`. A reader of version 2 SHOULD also read version 1 documents, and section 4 says how.

Version 1.0 means versions 1.0.0, 1.0.1, 1.0.2 and 1.0.4, which all define the same documents. No version 1.0.3 was released. Where this text says version 2.0, it means this version.

The format is named Open Sound Instrument Format, abbreviated OSIF. This specification also calls it “the format”.

**Goals**

- One file per library, playable as audio in any FLAC player.
- Deterministic export to XI (FastTracker 2), ITI (Impulse Tracker) and XRNI (Renoise).
- Best-effort export to Dirtywave M8. The M8 mapping is informative, and no exporter is specified.
- Small files: lossless audio stored once and shared between instruments.
- A specification complete enough to implement from this text alone.

**Non-goals**

- Signal processing. Filter responses, interpolation and resampling are implementation-defined.
- Synth engines, effect chains, plugins, phrases and tables.
- Velocity layers and overlapping key ranges.
- Import from other formats, and round-trip guarantees.
- Lossy audio.

**Conventions**

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in BCP 14 (RFC 2119 and RFC 8174) when, and only when, they appear in capitals, as shown here.

- Sections 2 to 11 and section 13 are normative, apart from examples, text marked as informative, and sentences that give a reason for a rule.
- The rest of this section, section 12 and appendix A are informative.
- A normative sentence that states how the format is built or how a player behaves, such as “Keys with no entry are silent”, is a requirement even though it has no key word.
- A JSON example shows one valid value. Where an example and the text differ, the text governs. Where the published JSON Schema and the text differ, the text governs too.

This specification is licensed under the Apache License, Version 2.0.

Changes to this specification are proposed by pull request and may be accepted by the maintainers.

**Feature levels**

This summary is informative. Section 4 defines the core, the features and the rules, and section 11 defines what a player of each class implements.

The format has a core that every player implements, and four named features above it that a player may add in any combination. The core is close to what an XI instrument can store. An instrument lists the features it uses in `requires`, and a player skips an instrument that needs a feature it does not implement, and loads the rest of the file.

| Core | Features above the core |
| --- | --- |
| Container, forward and reversed regions, forward and ping-pong loops | `osif.sustainLoop`: sustain loops on regions and in point envelopes |
| Keymap, region gain and pan, one-shot and unpitched regions | `osif.filter`: the filter, and cutoff and resonance modulation |
| Point, `ahd` and `adsr` envelopes on volume and pan | `osif.modulation`: other pitch modulation, LFOs on volume and pan, `tracking` and `random` modulators, and complex modulators |
| One LFO on pitch, in the shapes and modes of XI’s auto-vibrato | `osif.polyphony`: voice limits other than 1 |
| Fadeout, velocity scaling of volume, and a voice limit of 1 | |

Tuning and annotations have no level: a player of any class may ignore them (sections 4 and 6).

## 2. Terminology

| Term | Meaning |
| --- | --- |
| File | A FLAC stream containing the audio and one JSON document. |
| Document | The JSON object stored in the file. It never means this specification. |
| Frame | One sample instant across all channels of the decoded audio. Frame 0 is the first. |
| Region | A contiguous range of frames, with its own loops and root pitch. Regions belong to the file and are shared by instruments. |
| Instrument | A keymap plus playback settings, a filter and modulators. |
| Key | A MIDI key number from 0 to 127. |
| Key range | An inclusive range of keys assigned to one region. |
| Keymap | An instrument’s list of key ranges. Each key maps to at most one region. |
| Voice | One sounding note of one instrument. |
| Note-on, note-off | The events that start a voice and begin its release. |
| Held | The state of a voice between its note-on and its note-off. |
| Release | The state of a voice after its note-off. |
| Cut | To end a voice with the 5 ms cut fade of section 7, because a new note needs its place. |
| Modulator | A source of a time-varying control value for one voice. |
| Target | The parameter a modulator drives. The word is not used alone for an export format. |
| Envelope | A modulator of type `points`, `ahd` or `adsr`. An envelope has finished when it has passed its last point or completed its final stage. |
| Point envelope | A modulator of type `points`, or the envelope of the same shape in a target format. |
| Complex modulator | A modulator together with the modulators that modulate its amount or rate. |
| Time value | A duration tagged with its unit, in seconds or beats. |
| Beat | One quarter note at the host tempo. |
| Player | Software that reads a file and produces sound from it. |
| Host | The environment a player runs in. It supplies notes, tempo, transport time and the playback context. |
| Reader, writer, exporter | The conformance classes of section 11. |
| Reference renderer | The project’s offline player, described in section 11. |
| Export | Conversion of one instrument to another format. |
| Target format | The format an export writes: XI, ITI, XRNI or M8. |
| Profile | The set of limits a target format imposes. |
| Exact, lowered, dropped | The three possible outcomes for a feature during export (section 10). |
| Best effort | The entry used for M8, whose mapping is informative. No result is defined. |
| Baking | Evaluating modulators and writing the result as a point envelope. |
| Level | What a field value belongs to: the core, one feature, or neither (section 4). Levels are not ordered. |
| Core | The field values that affect playback and belong to no feature. Every player implements them (section 4). |
| Feature | A named group of field values above the core, such as `osif.filter`, which an instrument declares in `requires` (section 4). No feature contains or depends on another. |
| Use | An instrument uses a feature when it meets the condition section 4 gives for that feature. |
| Core instrument | An instrument that uses no feature. |
| Implement | A player implements a feature when it plays every value of that feature as specified. A reader that plays nothing, such as a validator, implements a feature when it applies every rule of that feature. |
| Skip | To leave one instrument out of what a reader loads, and load the rest of the file. A skipped instrument cannot be played (section 4). |
| Core player, full player | A player that implements the core, and one that also implements every feature (section 11). |
| Annotation | Descriptive data that never affects playback (section 4). |
| Extension | Data under an `extensions` object, defined outside this specification (section 4). |
| ADSR | Attack, decay, sustain, release. |
| AHD | Attack, hold, decay. |
| BPM | Beats per minute. |
| FLAC | Free Lossless Audio Codec. |
| ITI | The instrument file of Impulse Tracker. |
| JSON | JavaScript Object Notation. |
| LFO | Low-frequency oscillator. |
| LUFS | Loudness units relative to full scale. |
| M8 | The Dirtywave M8 tracker. |
| MIDI | Musical Instrument Digital Interface. |
| PCM | Pulse-code modulation, uncompressed digital audio. |
| XI | Extended Instrument, the instrument file of FastTracker 2. |
| XRNI | The instrument file of Renoise. |

## 3. Container

A file is a native FLAC stream with the document stored in one application metadata block. No ZIP or other wrapper is used.

**Audio**

- The stream MUST be native FLAC, not Ogg FLAC.
- Audio MUST be integer PCM at 8, 16 or 24 bits per sample, with 1 or 2 channels.
- Any sample rate FLAC supports is allowed.
- The STREAMINFO block MUST contain the total sample count, which FLAC counts per channel and which therefore equals the number of frames, and a non-zero MD5 signature of the decoded audio.

**Document block**

- The file MUST contain exactly one APPLICATION metadata block carrying the format’s application ID, OSIF.
- The block data after the 4-byte ID is the document, encoded as UTF-8 JSON without a byte order mark.
- The document MUST NOT exceed 16,777,211 bytes, the capacity of one FLAC metadata block less the ID.
- Readers MUST ignore all other metadata blocks. Writers MAY include tags, pictures and seek tables.

**Seek table**

A player starts a voice at a region’s first frame, which can lie anywhere in the stream. A FLAC decoder without a seek table finds that frame by searching the stream, and with one it goes straight to the nearest seek point before it.

- Writers SHOULD include a SEEKTABLE block with a seek point at the `start` frame of every region. Regions that start on the same frame share one point.
- Writers MAY add further seek points, such as points at loop starts or at regular intervals.
- The seek table is part of the FLAC stream, not of the document. A FLAC decoder uses it to seek, and the rule above that readers ignore other blocks still holds for the document: a reader MUST NOT depend on the seek table being present or complete.

**Padding**

Editing the document changes the size of the `OSIF` block. A PADDING block lets an editor absorb that change in place, without rewriting the audio that follows the metadata.

- Writers SHOULD place a PADDING block directly after the `OSIF` block, of at least 4,096 bytes or one quarter of the document’s size, whichever is larger.
- When an editor rewrites the document, it SHOULD take the bytes it needs from that padding, or give back the bytes it frees, so that the two blocks together keep their size and the audio does not move.
- When the new document does not fit, the editor rewrites the file and SHOULD add fresh padding by the rule above.

**Application ID**

- The application ID is the four ASCII bytes `OSIF`, which is 0x4F534946.
- FLAC application IDs are registered with IANA, first come first served, under RFC 9639.
- `OSIF` was not in the [IANA registry](https://www.iana.org/assignments/flac/flac.xhtml) on 20 December 2026. The project requested its registration on 22 December 2026. Until IANA lists it, it is not registered to this project.

**File name**

- Files SHOULD use the double extension `.osif.flac`, for example `dusty-kit.osif.flac`.
- The final `.flac` lets every audio tool open the file, and `.osif` tells people and software what it also contains.
- A reader MUST identify a file by its `OSIF` application block, never by its name. A file named only `.flac` is valid.
- The media type is that of FLAC, `audio/flac`. The format defines no media type of its own.

**Integrity**

All positions in the document are frame offsets into the decoded audio, so they are independent of encoder version and settings. Editing or resampling the audio invalidates them. To detect this, the document records the expected audio properties:

```json
"audio": {
  "sampleRate": 44100,
  "channels": 1,
  "bitsPerSample": 16,
  "frames": 529200,
  "md5": "9e107d9d372bb6826bd81d3542a419d6"
}
```

- A reader MUST compare `sampleRate`, `channels`, `bitsPerSample` and `frames` with STREAMINFO, and `md5` with the STREAMINFO signature.
- On any mismatch the reader MUST treat the document as invalid and MUST NOT use its frame positions.
- The identity of the audio is its decoded PCM. The bytes of the FLAC file are not stable across encoders and MUST NOT be used as an identity.

## 4. Document model

The document is one JSON object holding the audio description, the regions and the instruments.

```json
{
  "format": "OSIF",
  "version": "2.0.0",
  "audio": { },
  "regions": [ ],
  "instruments": [ ],
  "annotations": { },
  "meta": { "name": "", "author": "", "license": "", "copyright": "", "url": "", "description": "", "tags": [ ] },
  "extensions": { }
}
```

**Versioning**

- `version` is a semantic version of this specification. A JSON Schema is published for every version.
- A reader MUST reject a document whose major version it does not implement.
- Within a major version, a reader MUST ignore fields it does not know, and SHOULD preserve them when it rewrites the file. A field that changes playback is never added to a major version without a feature that declares it (Feature levels, below), so an ignored field never changes how an instrument sounds.
- A reader of version 2 SHOULD also read documents of major version 1. They differ from version 2 only in the two names of section 1: the reader takes `voice.fadeout` as `voice.fadeOut`, and a `tracking` `source` of `note` as `key`, and otherwise reads the document as version 2.0. Features, `requires` and every rule are the same in both.
- A name belongs to its version. In a version 2 document `fadeout` is a field the reader does not know, which it ignores, and a `source` of `note` breaks a rule. In a version 1 document the same holds for `fadeOut` and for a `source` of `key`.
- A writer writes one version. It MUST NOT mix the names of two versions in a document.
- Version 0.1.0 was a draft before major version 1. Its fields mean the same as in version 1.0, and its documents declare no features. A reader MAY read a version 0.1.0 document. If it does, it MUST work out the features each instrument uses by the rules below and treat them as declared, and MUST otherwise read the document as version 1.0.

**Invalid documents**

Writers MUST produce valid documents. A reader that finds a document breaking a rule of this specification rejects the whole file, and never repairs a value silently, for example by clamping it.

| Error | Effect |
| --- | --- |
| The JSON does not parse, `format` is not `OSIF`, the major version is unknown, the integrity check fails, region ids repeat, or the file has more than one `OSIF` block | The reader MUST reject the file. |
| A region breaks a rule, such as a loop outside the region | The reader MUST reject the file, even when no instrument maps that region. |
| An instrument breaks a rule, such as overlapping key ranges or an `of` that names no modulator | The reader MUST reject the file, unless it skips the instrument for a feature of a later version (Feature levels, below). |
| `annotations` or `meta` break a rule | The reader MUST ignore that object. Playback is unaffected. |

- A reader MUST NOT load part of a rejected file, such as the instruments that are themselves valid.
- A reader SHOULD report why it rejected a file, naming each region and instrument at fault.
- An exporter MUST NOT export from a file that a reader would reject.
- Rejecting the whole file is the rule for version 2.0. A later version may let readers skip only the affected instruments (section 12).
- Skipping an instrument whose `requires` lists an extension or a feature the reader does not implement is not an error, and the rest of the file loads (Extensions and Feature levels, below).

**Size limits**

The limits below are minimums. Every reader MUST accept a document within them, and writers SHOULD stay within them so that files load everywhere. A reader MAY accept more, and MAY reject a file that exceeds them.

| Quantity | Minimum a reader accepts |
| --- | --- |
| Regions per file | 4,096 |
| Instruments per file | 256 |
| Modulators per instrument | 64 |
| Points per point envelope | 1,024 |

The document size limit of section 3, the region limit of the keymap and the entry limit of the tuning map (section 6) are hard limits and apply to every file.

**Meta**

`meta` describes the library as a whole. Every field is optional, and none affects playback.

| Field | Type | Definition |
| --- | --- | --- |
| `name` | String | Name of the library. |
| `author` | String | The person or group that made it. |
| `license` | String | An [SPDX license expression](https://spdx.org/licenses/), such as `CC-BY-4.0`. A licence that SPDX does not list uses `LicenseRef-` followed by a name. |
| `copyright` | String | Copyright notice. |
| `url` | String | Home page or source of the library. |
| `description` | String | Free text. |
| `tags` | Array of strings | Keywords, each 1 to 32 lowercase characters, such as `drums`. |

- The document’s `meta` is authoritative. Writers MAY mirror it in FLAC Vorbis comments, which readers ignore (section 3).
- `meta` is dropped on every export, except that exporters MAY use `name` where a target format has a field for it.

**Units**

Every field that measures time or position states its unit. There is no global time base, and tracker ticks are never stored.

| Measured quantity | Form | Example |
| --- | --- | --- |
| Position in the audio | Non-negative integer, in frames | `"start": 4410` |
| Duration in real time | Object with key `seconds` | `{"seconds": 0.012}` |
| Duration that follows tempo | Object with key `beats`, a fraction as numerator and denominator | `{"beats": [1, 4]}` |
| Rate in real time | Object with key `hz` | `{"hz": 5.5}` |
| Rate that follows tempo | Object with key `beats`, the length of one cycle | `{"beats": [1, 3]}` |

- A time value or rate value MUST contain exactly one of its allowed keys.
- In `beats`, both numbers MUST be integers, and the denominator MUST be positive. One beat is one quarter note.
- No other spellings, such as milliseconds, are allowed.

**Numbers and ranges**

- Numbers are finite JSON numbers, read as IEEE 754 doubles. Fields defined as integers MUST have no fractional part.
- Gain is linear, and 1 is unity. Instrument volume runs from 0 to 1, and region gain may exceed 1.
- Pan runs from -1 (left) to +1 (right).
- Pitch offsets are in cents.

**Identifiers and names**

- An `id` is 1 to 64 characters from `A-Z a-z 0-9 _ -`, unique among objects of its kind in the document.
- `name` is free UTF-8 text.
- `shortName` is optional printable ASCII of at most 12 characters. Exporters use it for targets with short name fields, and otherwise truncate `name`.

**Extensions**

- The document, regions, instruments and modulators MAY each carry an `extensions` object.
- Its keys are reverse-domain names, such as `org.example.granular`. Readers MUST ignore keys they do not know.
- An instrument MAY list extension keys in `requires`. A reader that does not implement every listed key MUST skip that instrument.
- `requires` also lists the features of this specification that the instrument uses, as defined below. Those names begin with `osif.`, and an extension key MUST NOT.
- This is the route for sound sources other than samples. Version 2.0 defines sample playback only.

**Feature levels**

Every field value that affects playback has one level: it is core, or it belongs to exactly one feature. The table below, with the modulator rule of section 9.8, defines which values belong to which feature. Every other value that affects playback is core. The Level columns of the tables in sections 5 to 8 restate this field by field, and where they differ from the table below, the table governs.

Every player implements the whole core (section 11). The core was chosen to be close to what XI stores, so that a core instrument exports to XI with little loss. That is the reason for the choice and not its definition: the core has none of XI’s limits on counts, ranges and resolution, which section 10 lowers, and section 9.8 lists the core values that XI does not store.

Version 2.0 defines four features, the same four as version 1.0. They are independent: no feature contains another, none depends on another, and they have no order. A player MAY implement any combination of them.

| Feature | What it adds to the core | An instrument uses it when |
| --- | --- | --- |
| `osif.sustainLoop` | Sustain loops on regions (section 5) and in point envelopes (section 9.3). | A region its keymap maps has a `sustainLoop`, or one of its `points` modulators has `sustain` as a pair `[i, j]` with i < j. |
| `osif.polyphony` | Voice limits other than 1: no limit, and limits of 2 or more (section 7). | `voice.maxVoices` is present and is not 1. |
| `osif.filter` | The filter (section 8), and every modulator on `cutoff` or `resonance`, of any type (section 9). | It has a `filter` whose `mode` is not `off`, or a modulator whose target is `cutoff` or `resonance`. |
| `osif.modulation` | Every modulator on `volume`, `pan`, `pitch`, `mod.amount` or `mod.rate` that is not core (section 9.8). | Its modulators, leaving out those whose target is `cutoff` or `resonance`, are not core by the rule of section 9.8. |

An instrument that uses none of them is a core instrument.

These points follow from the table and are stated to remove doubt:

- Features are used by instruments, never by a file or a region. A region’s `sustainLoop` counts for each instrument whose keymap maps that region, and for no other. A region that no instrument maps counts for none, and its `sustainLoop` MUST still be valid.
- One instrument can use several features, and one modulator can count for two. A `points` modulator on `cutoff` whose `sustain` is a pair with i < j uses `osif.filter` and `osif.sustainLoop`. A modulator on `mod.amount` or `mod.rate` uses `osif.modulation` whatever its `of` names, so one that modulates a `cutoff` modulator makes the instrument use `osif.filter` and `osif.modulation`.
- `osif.filter` covers all six modulator types on its two targets, with the random generator of section 9.7. A player that implements `osif.filter` and not `osif.modulation` implements `lfo`, `tracking` and `random` modulators on `cutoff` and `resonance`, and on no other target.
- A `filter` whose `mode` is `off` or absent has no effect and uses no feature, whatever its other fields hold. A modulator on `cutoff` or `resonance` uses `osif.filter` even in an instrument with no such filter, where it has nothing to act on and no effect.
- An absent `maxVoices` is the default, 1, and is core.

Declaring features:

- An instrument’s `requires` MUST list the name of every feature the instrument uses, and MUST NOT list a feature it does not use. The order of `requires` carries no meaning.
- Names in `requires` that begin with `osif.` are reserved for features of this specification.
- An instrument whose `requires` does not match the features it uses breaks a rule of this section, and the rules for invalid documents apply.

Reading files that use features:

- Whether a file is valid does not depend on what the reader implements. A reader checks every rule of this version, including the rules for values of features it does not implement and the rule that `requires` matches the features used. A core player therefore rejects a file whose filter has a `slope` of 18, exactly as a full player does.
- A reader MUST skip an instrument whose `requires` names a feature the reader does not implement, including a name from a later version that the reader does not know. Skipping is not an error, and the rest of the file loads.
- A reader cannot work out whether an instrument uses a feature it does not know. It applies the rule that `requires` matches the features used to the four features of this version only.
- A name in `requires` that begins with `osif.` and that this version does not define is a feature of a later version. The instrument can hold values that only the later version defines, such as a seventh modulator type, and the reader cannot tell those from errors. A reader therefore reads an instrument’s `id` and `requires` before the rest of it. When `requires` names a feature of a later version, the reader MUST skip the instrument and MUST NOT reject the file for anything else in it. Its `id` MUST still be valid and unique.
- An instrument skipped for any other reason, which is a feature of this version that the reader does not implement or an extension, is checked like any other, and an error in it rejects the file (Invalid documents, above). The reader knows every rule that applies to it, because an extension keeps its data under `extensions`.
- Regions and the document itself are always checked, whichever instruments are skipped.
- A reader that rewrites the file SHOULD keep a skipped instrument as it was stored.
- A reader SHOULD tell its user which instruments it skipped and which features they need.
- A reader that implements a feature MUST implement all of it, as specified.
- A player MAY play a skipped instrument without the features it lacks, but only when its user asks, and MUST NOT present the result as the instrument.

Fields with no level:

- `annotations`, `meta`, `name` and `shortName` never affect playback.
- `tuning` affects playback and is optional for every player, core or full: a player MAY ignore it (section 6). It is never listed in `requires`.
- `seed` affects only random values, which no core instrument has. A player MAY draw random values from another source (section 9.7).
- `extensions` are defined outside this specification. An instrument that needs one lists its key in `requires` (Extensions, above).

Features are stable:

- The definition of a feature does not change once the version that defines it is released.
- A later minor version adds no field or value to the core. A new field or value that changes playback MUST belong to a new feature, so that readers of earlier versions skip the instrument instead of ignoring the field.
- A later minor version adds a new value of an existing field only inside instruments, where a reader of an earlier version does not look once it has skipped the instrument. To regions and to the document itself it adds only new fields, which those readers ignore, because every reader checks every region.

**Annotations**

Annotations hold descriptive data about the audio, such as measurements and labels produced by analysis tools. The format defines where they are stored, and not what they contain.

```json
"annotations": {
  "osif.loudness": { "lufs": -16.4, "peak": 0.89 },
  "org.example.labels": {
    "version": "3",
    "generator": "labeler 0.4.1",
    "drum_class": { "value": "kick", "confidence": 0.91 },
    "beats": [0, 11025, 22050]
  }
}
```

- The document, each region and each instrument MAY carry an `annotations` object.
- Each key names a scheme, as a reverse-domain name. Each value MUST be a JSON object, whose content is defined by the scheme.
- Keys that begin with `osif.` are reserved for this specification. Version 2.0 defines one, `osif.loudness` (section 5).
- Annotations MUST NOT affect playback. A reader MUST ignore keys it does not know, and SHOULD preserve them when it rewrites the file.
- Annotations describe and never override. A detected pitch or tempo in an annotation has no effect on fields such as `root` or `referenceTempo`.
- A scheme’s object SHOULD contain `version`, the version of the scheme, and `generator`, the tool or model and its version that produced the values.
- A position in time inside an annotation SHOULD be a frame offset. In a region’s annotation it is counted from the region’s `start`, and in a document annotation from frame 0.
- Annotations are dropped on every export.

Annotations differ from extensions in one respect: an extension may change how an instrument sounds, and an annotation may not. Removing every annotation from a file leaves its playback unchanged.

## 5. Regions

A region is a range of frames in the file’s audio, with optional loops and a root pitch. Regions are defined once per file, and any instrument can use them.

```json
{
  "id": "kick",
  "name": "Kick 01",
  "start": 0,
  "end": 22050,
  "pitched": true,
  "root": { "key": 60, "cents": 0 },
  "loop": { "start": 8000, "end": 22050, "mode": "forward" },
  "sustainLoop": { "start": 4000, "end": 8000, "mode": "pingpong" }
}
```

| Field | Required | Definition | Level |
| --- | --- | --- | --- |
| `id` | Yes | Identifier, unique among regions. | Core |
| `name` | No | Display name. | None |
| `start` | Yes | First frame of the region, inclusive. | Core |
| `end` | Yes | Last frame of the region, exclusive. MUST be greater than `start` and at most `audio.frames`. | Core |
| `gain` | No | Linear gain, 0 or greater. Default 1. It multiplies the instrument’s volume for every voice on this region. | Core |
| `pan` | No | Pan, -1 to +1. Default 0. It is added to the instrument’s pan for every voice on this region. | Core |
| `pitched` | No | Default `true`. When `false`, the region plays at its recorded pitch on every key. | Core |
| `oneShot` | No | Default `false`. When `true`, the region ignores note-off and plays to its end. | Core |
| `reverse` | No | Default `false`. When `true`, the region plays backwards. | Core |
| `root` | No | The pitch the audio sounds at when played unchanged. Default is key 60 with 0 cents. | Core |
| `loop` | No | Loop that stays active for the whole life of the voice. | Core |
| `sustainLoop` | No | Loop that is active only until note-off. | `osif.sustainLoop` |
| `annotations` | No | Descriptive data about the region (section 4), including the loudness annotation defined below. | None |

A Level of None means the field never changes playback, or that a player MAY ignore it (section 4).

**Rules**

- Regions MAY overlap, and MAY leave gaps between them.
- A region has the channel count of the file.
- Loop positions are frame offsets relative to the region’s `start`. `start` is inclusive, `end` is exclusive, and `0 <= start < end <= region length` MUST hold.
- `mode` is `forward` or `pingpong`. The default is `forward`.
- A loop therefore always lies inside its region, so a region can be cut out as a standalone sample without changing its loops.

Loops are stored ready to play. The audio between a loop’s `start` and `end` MUST repeat without an audible seam as stored, either because it loops cleanly or because a crossfade was rendered into the audio before the file was written. The format has no crossfade setting. Any smoothing a player adds at loop boundaries is its own implementation detail.

**Root pitch**

`root` takes one of two forms:

- `{"hz": 261.6256}` gives the frequency directly.
- `{"key": 60, "cents": 0}` gives a MIDI key and an offset. It is always resolved in 12-tone equal temperament with key 69 at 440 Hz, whatever tuning the instrument uses.

**Playback with both loops**

While the key is held, playback cycles in `sustainLoop`. At note-off, playback leaves the sustain loop at its current position and continues forward, into `loop` if one is defined, or to the end of the region.

**One-shot regions**

A one-shot region suits drum hits, where a short trigger note must still play the whole sound.

- A voice playing a one-shot region ignores note-off. It is never put into release, and `fadeOut` does not start.
- Modulators still apply, and run as for a key that is never released. An `adsr` holds at its sustain level, while an `ahd` or a point envelope runs to its end.
- An envelope can therefore shorten a one-shot: the voice ends early when an envelope on volume finishes at zero.
- The voice limit (section 7) still cuts one-shot voices.
- A one-shot region MUST NOT define `sustainLoop`, and SHOULD NOT define `loop`.

**Reversed regions**

A reversed region lets a sound play backwards without storing it twice. Because regions may overlap, a forward and a reversed region can cover the same frames.

- Every region is either forward, which is the default, or reversed, which is set with `reverse`.
- A reversed region behaves as if its frames were stored in the opposite order. Playback starts at the region’s last frame and ends at its first.
- Loop positions in a reversed region are counted from the first frame played, which is the region’s last stored frame.
- On export, the exporter writes a forward region’s audio as stored and a reversed region’s audio in reversed order. Every target format therefore plays both, without a reverse setting of its own.

**Loudness annotation**

Audio is stored as authored and is never normalised by the format. A region MAY record how loud its stored audio is, under the reserved annotation key `osif.loudness`, so that a player can match loudness if its user asks.

```json
"annotations": {
  "osif.loudness": { "lufs": -16.4, "peak": 0.89 }
}
```

- `lufs` is the integrated loudness of the region in LUFS, measured as defined in Recommendation ITU-R BS.1770-5.
- For a region shorter than 400 ms, which is too short for that measurement’s gating, `lufs` is the K-weighted mean-square level of the whole region taken as one ungated block.
- `peak` is the largest absolute sample value in the region, as a fraction of full scale from 0 to 1.
- Both values describe the stored audio, before `gain` and before the instrument’s volume.
- Both can be recomputed from the audio at any time, so a writer MAY regenerate them.
- As with every annotation, the values never change playback on their own.

## 6. Instruments

An instrument maps keys to regions and defines how each voice is tuned, shaped and filtered. A file MAY contain any number of instruments, and they MAY share regions.

```json
{
  "id": "kit",
  "name": "Dusty Kit",
  "shortName": "DUSTYKIT",
  "volume": 1.0,
  "pan": 0.0,
  "keymap": [
    { "keys": [36, 36], "region": "kick" },
    { "keys": [38, 40], "region": "snare" }
  ],
  "tuning": { },
  "voice": { },
  "filter": { },
  "modulators": [ ],
  "referenceTempo": { "bpm": 125 }
}
```

| Field | Required | Definition | Level |
| --- | --- | --- | --- |
| `id`, `name`, `shortName` | `id` only | As in section 4. | Core for `id`, none for the names |
| `volume` | No | Base gain, 0 to 1. Default 1. | Core |
| `pan` | No | Base pan, -1 to +1. Default 0. | Core |
| `keymap` | Yes | Key assignments, defined below. | Core |
| `tuning` | No | Key frequencies, defined below. | None |
| `voice` | No | Voice behaviour (section 7). | Section 7 |
| `filter` | No | Filter (section 8). | Section 8 |
| `modulators` | No | Modulators (section 9). | Section 9.8 |
| `seed` | No | Seed for random values (section 9.7). An integer from 0 to 4294967295. Default 0. | None |
| `referenceTempo` | No | Default tempo for export and for hosts that supply none. Writers SHOULD set it on every instrument that uses a time or rate in beats. | Core |
| `requires` | No | Extension keys (section 4) and the features of this specification that the instrument uses (Feature levels, section 4). | Not applicable |
| `annotations` | No | Descriptive data about the instrument (section 4). | None |

**Keymap**

- Each entry assigns an inclusive range of MIDI keys, `[low, high]` with `0 <= low <= high <= 127`, to one region.
- Ranges MUST NOT overlap, so a key plays at most one region. There are no velocity layers.
- Keys with no entry are silent.
- An instrument can therefore use at most 128 distinct regions.

**Tuning**

Tuning is optional. Without it, keys follow 12-tone equal temperament with key 69 at 440 Hz.

```json
"tuning": {
  "referenceHz": 432,
  "frequencies": [
    { "key": 60, "hz": 256.0 },
    { "key": 61, "hz": 273.07 }
  ]
}
```

- `referenceHz` is the frequency of key 69 for keys not listed in `frequencies`. Default 440.
- `frequencies` assigns a frequency to individual keys. It MAY hold up to 128 entries, and each key MUST appear at most once.
- A full map of 128 entries expresses any scale, including just intonation and scales that do not repeat at the octave.

Tuning is advisory. The file carries the map, and each player decides whether to apply it. A player that does not support tuning ignores the `tuning` object and plays in 12-tone equal temperament with key 69 at 440 Hz. `tuning` is dropped on every export.

The frequency of a key that is not in the map is:

```latex
f(k) = \mathrm{referenceHz} \cdot 2^{(k - 69)/12}
```

For a pitched region, the playback ratio of a voice on key k is the key frequency over the region’s root frequency, adjusted by the pitch modulation p in cents:

```latex
\mathrm{ratio} = \frac{f(k)}{f_{\mathrm{root}}} \cdot 2^{p/1200}
```

For an unpitched region, the first factor is 1. How an implementation resamples to achieve the ratio is not specified.

**Tempo**

Times and rates in beats follow the host tempo. A player whose host supplies no tempo uses `referenceTempo`, and 125 BPM when that is absent. The same fallback is the default export tempo (section 10.3).

## 7. Voice behaviour

The `voice` object sets what happens to sounding voices when notes end or new notes arrive.

```json
"voice": {
  "maxVoices": 1,
  "fadeOut": { "seconds": 0.5 },
  "velocityAmount": 1
}
```

| Field | Default | Definition | Level |
| --- | --- | --- | --- |
| `maxVoices` | 1 | Integer, 0 or greater. The largest number of simultaneous voices of this instrument in one playback context. 0 means no limit. | Core at 1, `osif.polyphony` at any other value |
| `fadeOut` | None | Time value. A linear gain ramp from 1 to 0 that starts at note-off and multiplies the voice’s volume. | Core |
| `velocityAmount` | 1 | Depth of velocity scaling, 0 to 1. The voice’s volume is multiplied by 1 - a + a·velocity. At 1 volume follows velocity in full, and at 0 velocity has no effect on volume. | Core |

**Note lifecycle**

- A note-on carries a key from 0 to 127 and a velocity from 0 to 1, and starts one voice. Velocity scales the voice’s volume as set by `velocityAmount`.
- A note-off puts the voice into release: sustain loops and envelope sustains end, and `fadeOut` starts if defined. One-shot regions ignore note-off (section 5).
- A voice ends when playback reaches the end of its region with no active loop, when its fadeout completes, when a volume envelope finishes at zero, or when its cut fade completes.
- If an instrument has no `fadeOut` and no volume modulator with a release stage, a voice on a region that is not one-shot ends at note-off.

**Voice limit**

- The playback context is defined by the host, for example a track or a MIDI channel.
- A value of 0 means new notes never cut earlier ones.
- At any other value, a note-on that would exceed `maxVoices` cuts the oldest voice in that context.
- A cut voice does not stop at once. Its volume is multiplied by a linear gain ramp from 1 to 0 over 5 ms that starts at the note-on that cuts it, and the voice ends when the ramp reaches 0. The ramp removes the click a sudden stop would make. It runs alongside the voice’s envelopes, `fadeOut` and note-off, which continue as before.
- A voice in its cut fade no longer counts toward `maxVoices`, so the new note always gets a voice.
- A value of 1 therefore means every new note cuts the previous one. This is the classic tracker behaviour, and a drum hit that should cut itself uses it.
- The format defines no other rule for which voice is cut, and no note priority.
- The format defines no choke groups, in which one sound cuts another, within an instrument or between instruments. That belongs to the sequencer.

**Export**

| `maxVoices` | XI | ITI | XRNI | M8 |
| --- | --- | --- | --- | --- |
| 1 | Exact | Exact | Exact | Best effort |
| 0 | Dropped | Exact | Exact | Best effort |
| 2 or more | Dropped | Lowered to no limit | Lowered to no limit | Best effort |

XI stores no voice setting and FastTracker 2 always cuts, so a dropped value behaves as 1.

ITI and XRNI store the value as a new-note action: 1 is written as cut, and 0 as continue. A value of 2 or more has no equivalent in either format and is lowered to continue.

| `velocityAmount` | XI | ITI | XRNI | M8 |
| --- | --- | --- | --- | --- |
| 1 | Exact | Exact | Exact | Best effort |
| Below 1 | Dropped | Dropped | Exact | Best effort |

XI and ITI always scale note volume by the tracker’s note volume, so a dropped value behaves as 1.

## 8. Filter

An instrument has at most one filter, applied per voice. The format stores its parameters and leaves the filter’s exact response to the implementation.

```json
"filter": {
  "mode": "lowpass",
  "cutoff": { "hz": 1800 },
  "resonance": 0.35,
  "slope": 24
}
```

| Field | Default | Definition | Level |
| --- | --- | --- | --- |
| `mode` | `off` | One of `off`, `lowpass`, `highpass`, `bandpass`, `notch`. | Core at `off`, `osif.filter` at any other value |
| `cutoff` | Required unless `off` | Corner or centre frequency, as `{"hz": n}`. | `osif.filter`, with `mode` |
| `resonance` | 0 | From 0 (none) to 1 (the strongest the implementation offers without self-oscillation). | `osif.filter`, with `mode` |
| `slope` | 12 | Roll-off in dB per octave. MUST be 12 or 24. | `osif.filter`, with `mode` |

`cutoff`, `resonance` and `slope` take their level from `mode`. While `mode` is `off` or absent they MUST still be valid, have no effect, and use no feature (section 4).

**Export**

| Filter | XI | ITI | XRNI | M8 |
| --- | --- | --- | --- | --- |
| Low-pass, 12 dB | Dropped | Exact | Exact | Best effort |
| Low-pass, 24 dB | Dropped | Lowered to 12 dB | Exact | Best effort |
| High-pass, band-pass, notch | Dropped | Dropped | Exact | Best effort |

When a filter is dropped, every modulator that targets its cutoff or resonance is dropped with it (section 10).

## 9. Modulation

An instrument’s `modulators` array lists control sources, each driving exactly one target. Six modulator types and seven targets are defined, and the set is closed in version 2.0.

```json
"modulators": [
  { "id": "amp", "type": "adsr", "target": "volume", "amount": 1.0,
    "attack": {"seconds": 0.012}, "decay": {"seconds": 0.2},
    "sustain": 0.7, "release": {"seconds": 0.4} },
  { "id": "vib", "type": "lfo", "target": "pitch", "amount": 30,
    "shape": "sine", "rate": {"beats": [1, 4]}, "trigger": "retrigger",
    "fadeIn": {"seconds": 0.5} },
  { "id": "vibDepth", "type": "tracking", "target": "mod.amount", "of": "vib",
    "amount": 1.0, "source": "velocity", "in": [0, 1], "out": [0.2, 1.0] }
]
```

### 9.1 Common fields

| Field | Required | Definition |
| --- | --- | --- |
| `id` | Yes | Identifier, unique among the instrument’s modulators. |
| `type` | Yes | One of `points`, `ahd`, `adsr`, `lfo`, `tracking`, `random`. |
| `target` | Yes | One of the targets in 9.2. |
| `amount` | Yes | Depth, in the unit of the target. |
| `of` | For `mod.*` targets | The `id` of the modulator being modulated. |

**Complex modulators**

- A modulator with a `mod.amount` or `mod.rate` target MUST name, in `of`, a modulator of the same instrument.
- A modulator together with the modulators that name it in `of` is a complex modulator.
- The modulator named in `of` MUST NOT itself have a `mod.*` target. A complex modulator therefore has a depth of one and cannot contain a cycle.
- The document sets no limit on the number of modulators. Export profiles do.
- Velocity scales volume through `voice.velocityAmount` (section 7). It affects any other target only through a `tracking` modulator.

### 9.2 Targets

Each modulator produces a value v. Its range depends on the target: unipolar is 0 to 1, bipolar is -1 to +1. In the formulas, a is the modulator’s `amount`, and the sum or product runs over all modulators with that target.

| Target | Unit of `amount` | Range of v | Result |
| --- | --- | --- | --- |
| `volume` | Depth, 0 to 1 | Unipolar | `instrument.volume` × `region.gain` × velocity factor (section 7) × product of (1 - a + a·v) |
| `pan` | Pan units | Bipolar | `instrument.pan` + `region.pan` + sum of a·v, clamped to -1..+1 |
| `pitch` | Cents | Bipolar | Sum of a·v, used as p in section 6 |
| `cutoff` | Cents | Unipolar | `filter.cutoff` × 2^(sum of a·v / 1200) |
| `resonance` | Resonance units | Unipolar | `filter.resonance` + sum of a·v, clamped to 0..1 |
| `mod.amount` | Depth, 0 to 1 | Unipolar | `amount` of the modulator named in `of` × product of (1 - a + a·v) |
| `mod.rate` | Multiplier, above 0 | Unipolar | Rate factor r = product of (1 + (a - 1)·v) |

- For `volume` and `mod.amount`, an amount of 1 lets the modulator take the result to zero, and an amount of 0.3 varies it between 70% and 100%.
- A rate factor r multiplies every rate of the modulator named in `of` and divides every duration.
- `mod.rate` MUST NOT be applied to a `tracking` or `random` modulator, which have no time parameters.
- Envelopes output 0 to 1 on unipolar targets. On bipolar targets, the values of a point envelope MAY span -1 to +1, while `ahd` and `adsr` stay within 0 to 1.

For `mod.rate`, the amount is the rate multiplier reached when v is 1. An amount of 2 doubles the rate of the modulator named in `of` at full modulation, an amount of 0.5 halves it, and v at 0 leaves it unchanged.

### 9.3 `points`

A point envelope stores its shape directly as data. It is also the form that other modulators are baked to for XI and ITI.

```json
{ "id": "env", "type": "points", "target": "volume", "amount": 1.0,
  "points": [
    { "time": {"seconds": 0},    "value": 0 },
    { "time": {"seconds": 0.01}, "value": 1 },
    { "time": {"seconds": 0.4},  "value": 0.5 },
    { "time": {"seconds": 1.2},  "value": 0 }
  ],
  "sustain": 2 }
```

- `points` holds at least one point. The first point’s time MUST be zero, and times MUST increase strictly.
- All points of one modulator MUST use the same time unit.
- The value between two points is a straight line. The format has no curved segments.
- `sustain` is optional. As an index, the envelope holds at that point until note-off. As a pair `[i, j]` with i ≤ j, it loops between those points until note-off. A pair with i equal to j is a sustain point and means the same as the index i, as with an ITI sustain loop whose start and end are the same node. A pair with i greater than j is invalid.
- Every index in `sustain` or `loop` MUST refer to a point in `points`.
- `loop` is optional. As a pair `[i, j]` with i < j, the envelope loops between those points indefinitely, before and after note-off.
- After the last point, the envelope holds its final value.

### 9.4 `ahd` and `adsr`

| Type | Fields | Behaviour |
| --- | --- | --- |
| `ahd` | `attack`, `hold`, `decay` (time values) | Rises from 0 to 1 over `attack`, stays at 1 for `hold`, falls to 0 over `decay`. Note-off has no effect. |
| `adsr` | `attack`, `decay`, `release` (time values), `sustain` (0 to 1) | Rises to 1, falls to `sustain`, holds until note-off, then falls from its current value to 0 over `release`. |

Every stage is a straight line.

### 9.5 `lfo`

| Field | Default | Definition |
| --- | --- | --- |
| `shape` | Required | `sine`, `triangle`, `square`, `rampUp`, `rampDown` or `random`. |
| `rate` | Required | Rate value: `{"hz": n}`, or `{"beats": [n, d]}` as the length of one cycle. |
| `phase` | 0 | Starting phase, from 0 to 1. |
| `trigger` | `retrigger` | `free`, `retrigger` or `once`. |
| `fadeIn` | None | Time value. The output is scaled linearly from 0 to 1 over this time from note-on. |

Bipolar output at phase x, from 0 up to but not including 1:

| Shape | Value |
| --- | --- |
| `sine` | sin(2πx) |
| `triangle` | 0 at x = 0, +1 at 0.25, 0 at 0.5, -1 at 0.75, linear between |
| `square` | +1 for x < 0.5, otherwise -1 |
| `rampUp` | 2x - 1 |
| `rampDown` | 1 - 2x |
| `random` | A new uniform value in -1..+1 at the start of each cycle, held for the cycle |

- Unipolar output is (bipolar + 1) / 2.
- `retrigger` starts the phase at `phase` on every note-on.
- `once` does the same, runs one cycle, and then holds the value reached at the end of the cycle.
- `free` takes its phase from the host’s transport time, so all voices share it.

### 9.6 `tracking` and `random`

Both produce one value at note-on that stays constant for the life of the voice.

| Type | Fields | Value |
| --- | --- | --- |
| `tracking` | `source` (`key` or `velocity`), `in` `[low, high]`, `out` `[low, high]` | The source is mapped linearly from the `in` range to the `out` range and clamped. `key` is the key number 0 to 127, and `velocity` runs 0 to 1. |
| `random` | `out` `[low, high]` | A uniform random value in the `out` range. |

The `out` range MUST lie within the range of v for the target.

### 9.7 Random numbers

Random values come from the xoshiro128\*\* generator, seeded through a 32-bit mixing function. Both use only 32-bit unsigned arithmetic, so they run unchanged in browsers and on small processors.

The generator is specified exactly so that the same file and the same notes give the same values in every implementation. All arithmetic wraps at 32 bits, and `>>` is a logical shift.

```
mix(z):
  z = (z xor (z >> 16)) * 0x85EBCA6B
  z = (z xor (z >> 13)) * 0xC2B2AE35
  return z xor (z >> 16)

init(seed, noteIndex, modulatorIndex):
  a = mix(seed + 0x9E3779B9)
  a = mix((a xor noteIndex) + 0x9E3779B9)
  a = mix((a xor modulatorIndex) + 0x9E3779B9)
  for i in 0..3:
    a    = a + 0x9E3779B9
    s[i] = mix(a)
  if s[0], s[1], s[2] and s[3] are all 0: s[0] = 1

step():
  result = rotl(s[1] * 5, 7) * 9
  t      = s[1] << 9
  s[2] = s[2] xor s[0]
  s[3] = s[3] xor s[1]
  s[1] = s[1] xor s[2]
  s[0] = s[0] xor s[3]
  s[2] = s[2] xor t
  s[3] = rotl(s[3], 11)
  return result
```

`rotl(x, k)` rotates a 32-bit value left by k bits.

- A 32-bit output n becomes a value u from 0 up to but not including 1 as u = (n >> 8) / 2^24.
- A `random` modulator maps u to its `out` range as low + u · (high - low). An `lfo` with the `random` shape uses 2u - 1.
- Every modulator of every voice has its own generator, so the order in which voices are processed cannot change the result.
- `seed` is the instrument’s `seed`.
- `noteIndex` counts the instrument’s note-ons from 1, starting when playback starts, and wraps at 32 bits. A `free` LFO uses 0.
- `modulatorIndex` is the modulator’s position in the `modulators` array, counted from 0.
- A `random` modulator takes the first output. A `random`-shape LFO takes one output per cycle, the first at the start of its first cycle.

Test vectors, as the first three outputs of `step` after `init`:

| seed | noteIndex | modulatorIndex | Outputs |
| --- | --- | --- | --- |
| 0 | 0 | 0 | 0xf4f68d2b, 0xaf7616d4, 0x23e1641e |
| 42 | 1 | 0 | 0xb3dc99bb, 0x74be2fa5, 0xdced68a5 |
| 4294967295 | 7 | 3 | 0xedbcc059, 0xee4d9758, 0x34ff3ec3 |

The reference renderer and all conformance tests MUST use this generator. A real-time player MAY use any other source of random values. `seed` is dropped on every export.

### 9.8 Levels

This section gives the level of every modulator. It is part of the definition of the features in section 4.

Modulators whose target is `cutoff` or `resonance` belong to `osif.filter`, whatever their type. Set them aside. The instrument’s other modulators are core when both of these hold:

- Each one is either an envelope on volume or pan, which is a `points`, `ahd` or `adsr` modulator with target `volume` or `pan`, or a core vibrato, which is an `lfo` with target `pitch`, shape `sine`, `square`, `rampUp` or `rampDown`, a `trigger` that is absent or `retrigger`, and a `phase` that is absent or 0.
- At most one of them is a core vibrato.

Otherwise the instrument uses `osif.modulation`. The rule is about the instrument’s modulators together: with two core vibratos, the instrument uses `osif.modulation`, and it does not matter which of the two is counted as the one above the core.

Separately, a `points` modulator on any target whose `sustain` is a pair `[i, j]` with i < j uses `osif.sustainLoop`.

The core modulators are the ones XI stores as its volume and pan envelopes and its auto-vibrato. The table sets out the same rule case by case.

| Modulators | Level |
| --- | --- |
| `points`, `ahd` and `adsr` on `volume` or `pan`, any number, with times in seconds or beats | Core |
| A `points` `sustain` as an index, or as a pair `[i, i]` | Core |
| A `points` `sustain` as a pair `[i, j]` with i < j, on any target | `osif.sustainLoop`, as well as the level of the modulator |
| A `points` `loop` | Core |
| One `lfo` on `pitch`: shape `sine`, `square`, `rampUp` or `rampDown`, trigger `retrigger`, phase 0, any `rate`, `amount` and `fadeIn` | Core |
| An `lfo` on `pitch` with shape `triangle` or `random`, a phase above 0, or trigger `free` or `once` | `osif.modulation` |
| A second `lfo` on `pitch`, or `points`, `ahd` or `adsr` on `pitch` | `osif.modulation` |
| An `lfo` on `volume` or `pan` | `osif.modulation` |
| `tracking` and `random` | `osif.modulation` |
| Any modulator on `mod.amount` or `mod.rate` | `osif.modulation` |
| Any modulator on `cutoff` or `resonance`, of any type | `osif.filter` |

Three core cases export to XI with a loss beyond rounding, splitting and baking, because they cost a player nothing: an unpitched region mapped to a key range plays at the key’s pitch on XI (section 10.4), a `velocityAmount` below 1 is dropped on XI (section 7), and a `points` `loop` is dropped when other envelopes on the same target are baked with it (section 10.5).

## 10. Export

Export converts one instrument to one target format and never refuses: every feature ends as exact, lowered or dropped. Two conforming exporters given the same instrument, target and tempo MUST produce the same result.

### 10.1 Outcomes

| Outcome | Meaning |
| --- | --- |
| Exact | The target represents the feature natively, within its numeric resolution. |
| Lowered | The feature is replaced by a defined approximation. |
| Dropped | The feature is removed, and the target’s default behaviour applies. |

The M8 columns in sections 7, 8 and 10 are informative. “Best effort” in them means that no result is defined.

### 10.2 Order of rules

An exporter MUST apply these steps in order.

1. **Split.** If the instrument uses more regions than the profile allows, divide the keymap in ascending key order into groups that each fit. Each group becomes one output file.
2. **Drop.** Remove every feature the profile marks as dropped. Drops cascade: a modulator whose target was dropped is dropped, and so is any modulator that names it in `of`.
3. **Resolve conflicts.** Apply the profile’s conflict rules to what remains.
4. **Bake.** Where the target format needs a point envelope, evaluate all remaining modulators of that target together, and write the combined result as a point envelope (10.5).
5. **Convert time.** Convert seconds and beats to the target format’s unit using the export tempo.
6. **Convert audio.** Write each used region as a separate sample, reversed where the region is reversed, and convert channels and bit depth.
7. **Report.** Emit the export report (10.6).

Steps 2 and 3 are ordered so that a dropped feature frees capacity. On ITI, a dropped high-pass filter removes its cutoff modulators, which leaves the shared envelope free for pitch.

### 10.3 Export tempo

- The export tempo is a parameter of the export. Its default is the tempo fallback of section 6: the instrument’s `referenceTempo`, and 125 BPM when that is absent.
- XI and ITI envelopes count tracker ticks. One tick lasts 2.5 / BPM seconds.
- Times that fall between ticks are rounded to the nearest tick, with halves rounded up.

### 10.4 Profiles and lowering

Profile limits:

| Limit | XI | ITI | XRNI | M8 (informative) |
| --- | --- | --- | --- | --- |
| Regions per output file | 16 | 99 | No limit | 128† |
| Keys addressed | 96 | 120 | 120 | 128 |
| Channels | Mono | Mono‡ | Stereo | Stereo |
| Bit depth | 16 | 16 | 24 | 24 |
| Points per envelope | 12 | 25 | 1000 | Not applicable |
| Largest envelope tick | 255 | 9999 | Not applicable | Not applicable |
| Envelope values | 0 to 64 | Volume 0 to 64; pan and pitch -32 to +32 | 0 to 1 | Not applicable |
| Modulators | Fixed slots\* | Fixed slots\* | No limit | 4 |
| Name length | 22 | 25 | No limit | 12 |

\* XI and ITI have no free modulators. Each instrument has a fixed set of places where modulation can be stored. XI has one volume envelope, one pan envelope and one auto-vibrato. ITI has one volume envelope, one pan envelope and one envelope shared between pitch and filter cutoff. However many modulators an instrument has, everything aimed at one target must be baked into that target’s single slot, and a target with no slot is dropped.

† An M8 sampler instrument holds one sample. Several regions can only be written as slices of that sample, mapped one per key in ascending order from the lowest key, so a keymap of any other shape is best effort.

‡ The ITI format has a stereo flag, but Impulse Tracker does not play stereo samples. Some later trackers do, but the profile follows Impulse Tracker.

The XI tick limit is the range FastTracker 2 accepts, although the file field is 16 bits wide. At 125 BPM, 255 ticks last 5.1 seconds. The XRNI point limit follows from the largest envelope length in Renoise, 1000.

Outcome of each feature:

| Feature | XI | ITI | XRNI | M8 (informative) |
| --- | --- | --- | --- | --- |
| More regions than the limit | Lowered: split into several files | Lowered: split into several files | Exact | Best effort |
| Stereo audio | Lowered: mean of left and right | Lowered: same | Exact | Exact |
| 24-bit audio | Lowered: rounded to 16-bit, no dither | Lowered: same | Exact | Exact |
| Forward and ping-pong loops | Exact | Exact | Exact | Best effort |
| Region sustain loop | Dropped | Exact | Lowered | Best effort |
| Region gain | Exact up to unity. Above unity lowered: applied to the audio data | Lowered: same | Exact | Best effort |
| Region pan | Exact: combined with the instrument’s pan and written as the sample’s pan | Exact: same | Exact | Best effort |
| Unpitched region | Exact when the region is mapped to a single key. Otherwise lowered: pitch follows the key | Exact | Exact | Exact |
| One-shot region | Lowered: volume envelope written with no sustain point and no fadeout | Lowered: same | Exact | Best effort |
| Reversed region | Exact: the audio is written reversed | Exact: same | Exact: same | Best effort |
| Tuning | Dropped | Dropped | Dropped§ | Best effort |
| Voice limit | Section 7 | Section 7 | Section 7 | Best effort |
| Filter | Section 8 | Section 8 | Section 8 | Best effort |
| Volume modulators | Lowered: baked to one envelope | Lowered: baked to one envelope | Exact | Best effort |
| Pan modulators | Lowered: baked to one envelope | Lowered: baked to one envelope | Exact | Best effort |
| Pitch modulators | First `lfo` lowered to auto-vibrato, others dropped | Lowered: baked to the pitch envelope | Exact | Best effort |
| Cutoff modulators | Dropped | Lowered: baked to the filter envelope | Exact | Best effort |
| Resonance modulators | Dropped | Dropped | Exact | Best effort |
| `mod.amount`, `mod.rate` | Lowered: baked | Lowered: baked | Lowered: baked | Best effort |
| `tracking` | Dropped | Note to pan lowered to pitch-pan separation, others dropped | Exact | Best effort |
| `random` | Dropped | Volume lowered to random variation, others dropped | Exact | Best effort |
| `free` LFO on a baked target | Dropped | Dropped | Exact | Best effort |
| LFO motion after the bake ends | Dropped | Dropped | Exact | Best effort |
| Sustain loop in `points` | Lowered: sustain at the first point of the pair | Exact | Exact | Best effort |
| Times in beats | Lowered: fixed at the export tempo | Lowered: same | Exact | Best effort |

§ Renoise 3.5 and later store a Scala tuning with the instrument. A lowering of `tuning` to it is not yet defined (section 12), so version 2.0 drops it.

Impulse Tracker has a random panning variation field, but does not implement it, so `random` on pan is dropped.

**Conflict rules**

- ITI stores pitch and filter cutoff in one shared envelope. When both have baked modulators after step 2, the cutoff takes the envelope and all pitch modulators are dropped.
- Splitting is the lowering for an instrument with more regions than the profile allows, which on XI means more than 16. Output files are numbered in ascending key order.

### 10.5 Baking

- A baked envelope carries every modulator of its target. Every envelope, every `retrigger` or `once` LFO and every complex modulator is combined into one point envelope.
- The exporter does not divide them between an envelope and the target format’s own LFO. The one exception is pitch on XI, which has no pitch envelope and so uses auto-vibrato.
- Baking evaluates the combined value once per tick from note-on, for a held voice. This gives one candidate point per tick.
- The held part of the bake ends at the first tick at or after the settle time of every modulator that is baked into the target, including the members of its complex modulators. The settle times are given in the table below.
- If any envelope of the target holds at a sustain, the tick that ends the held part is the baked envelope’s sustain point. Otherwise the baked envelope has no sustain point.
- The bake then continues with the release: the modulators are evaluated for a note-off at that tick, until the first tick at or after which every envelope has finished. When the target has no envelope, or none that responds to note-off, the release adds no points and the bake ends with the held part.
- An LFO’s motion up to the end of the bake is part of the baked envelope. Its motion after that cannot be represented and is dropped. Baking never creates a loop.

Settle time of each modulator, measured from note-on for a held voice:

| Modulator | Settle time |
| --- | --- |
| `points` with `sustain` | The time of the sustain point, or of the first point of a sustain loop. The envelope holds at a sustain. |
| `points` with `loop` and no `sustain` | The time of the second point of the loop, the first time it is reached. |
| `points` with neither | The time of the last point. |
| `ahd` | The sum of `attack`, `hold` and `decay`. |
| `adsr` | The sum of `attack` and `decay`. The envelope holds at a sustain. |
| `lfo` with `once` | The end of its single cycle. |
| `lfo` with `retrigger` | The end of the first whole cycle that ends at or after the end of `fadeIn`. With no `fadeIn`, the end of the first cycle. |
| `tracking`, `random` | Note-on, because the value is constant. |

- A cycle ends when the phase has advanced by 1 from where it started. Durations and cycle lengths are measured after any `mod.rate` modulation, which is part of the evaluation.
- An envelope has finished when an `ahd` has reached the end of `decay`, an `adsr` the end of `release`, and a `points` envelope its last point. A `points` envelope with a `loop` counts as finished when it first reaches the second point of the loop after note-off.
- For example, a pitch target on ITI with a single `retrigger` LFO at 5 Hz and no `fadeIn` bakes one cycle, 0.2 seconds, and then holds the value at the end of the cycle. With a `fadeIn` of 0.5 seconds, it bakes three cycles, to 0.6 seconds.
- Loops come only from point envelopes. When a target has a single modulator and it is a point envelope, its `sustain` and `loop` markers are written to the target format’s envelope unchanged.
- When a target has more than one modulator, `loop` markers are dropped, and a sustain loop is treated as a sustain at its first point.
- The bake stops at the profile’s largest envelope tick. A candidate at that tick is the last point, and the rest of the envelope is dropped. The export report lists the target as lowered, with the detail `truncated`.
- Each candidate value is clamped to the profile’s envelope value range.
- The candidates are reduced to the profile’s point count with the Visvalingam-Whyatt method, defined below.

**Point reduction**

1. Mark the first point, the last point, and every sustain and loop point as protected.
2. For each unprotected point, compute the area of the triangle formed with its two current neighbours. Time is measured in ticks, and value in the target format’s envelope units.
3. Remove the unprotected point with the smallest area. If several share the smallest area, remove the earliest.
4. Recompute the areas of the removed point’s two neighbours.
5. Repeat steps 3 and 4 until the point count is within the profile’s limit.

### 10.6 Export report

Every exporter MUST produce a report listing each feature that was lowered or dropped.

```json
{
  "target": "xi",
  "instrument": "lead",
  "tempo": { "bpm": 125 },
  "files": ["lead-1.xi", "lead-2.xi"],
  "results": [
    { "path": "/instruments/0/filter", "outcome": "dropped" },
    { "path": "/instruments/0/modulators/1", "outcome": "lowered", "detail": "auto-vibrato" },
    { "path": "/instruments/0/keymap", "outcome": "lowered", "detail": "split into 2 files" }
  ]
}
```

`path` is a JSON Pointer into the document. Features exported exactly are not listed.

## 11. Reference renderer and conformance

The project includes a reference renderer written in Go that renders notes offline to a WAV file. Its audio output is informative, because signal processing is implementation-defined.

**Renderer**

- Input: a file, an instrument `id`, a tempo, an output sample rate, and a list of notes with key, velocity, start time and duration.
- Pipeline: decode FLAC to PCM, build voices from the instrument, render, write WAV.
- It has no real-time mode, no host integration and no user interface.
- It is a full player of version 2.0: it implements the core and every feature, and it reads documents of version 1 and of version 0.1.0 (section 4).

**What is normative**

Conformance is tested on values that do not depend on signal processing:

- The frequency resolved for each key, in implementations that apply tuning (section 6).
- The value of every modulator, and of every target after combination, sampled at a fixed control rate (section 9).
- Random values, which are fixed by the generator and seed (section 9.7).
- Region and loop boundaries, in frames (section 5).
- Export output and export reports for XI, ITI and XRNI (section 10).

The reference renderer can write these values as test vectors, and other implementations are compared against them.

**Conformance classes**

| Class | Requirements |
| --- | --- |
| Reader | Validates the container and the integrity fields, rejects unknown major versions, ignores unknown fields and extensions, checks every rule of sections 3 to 9 whichever features it implements, honours `requires` for extensions and features, skips an instrument that requires a feature of a later version without checking the rest of it, handles invalid documents as in section 4, and accepts documents within the size limits of section 4. |
| Core player | A reader that plays every core instrument as sections 5 to 9 specify, and skips every instrument that uses a feature it does not implement. |
| Full player | A core player that also implements every feature this version defines. It skips an instrument only for an extension, or for a feature of a later version. |
| Writer | Produces documents that validate against the published JSON Schema and satisfy every MUST in sections 3 to 9, including the features listed in `requires`. |
| Exporter | Implements section 10 for at least one of XI, ITI or XRNI, and emits the export report. |

- A player is a core player, a full player, or a core player that implements some of the features. A claim of conformance for a player states which, and names the features: for example, “a core player of OSIF 2.0 with `osif.filter` and `osif.polyphony`”.
- A feature is implemented whole or not at all (section 4). A player that plays part of a feature does not implement it, and skips the instruments that use it.
- A player of any class MAY ignore `tuning` (section 6) and MAY use its own source of random values (section 9.7). Neither changes its class.
- An implementation can belong to several classes. The reference renderer is a reader and a full player.

## 12. Open issues

This section is informative. It records what was decided for versions 1.0 and 2.0 and what is left for a later version.

**Decisions settled**

These were settled on 20 December 2026 and are written into the sections named.

- [x] Application ID: the project registers `OSIF` with IANA (section 3).
- [x] Per-region pan: regions have `pan`, added to the instrument’s pan, in the core (sections 5 and 9.2).
- [x] `ahd` and `adsr` on volume and pan are core. LFOs on volume and pan are above the core (sections 1 and 9.8).
- [x] Velocity scales volume by default, through `voice.velocityAmount` (section 7).
- [x] Tempo fallback: `referenceTempo`, then 125 BPM, for both playback and export (sections 6 and 10.3).
- [x] Invalid documents: any error in the file, its regions or its instruments rejects the whole file for now. Errors in `annotations` and `meta` only cause that object to be ignored (section 4).
- [x] Size limits: minimums every reader accepts, not hard caps (section 4).
- [x] `meta` fields: seven optional fields, with `license` as an SPDX expression (section 4).

These were settled for version 1.0 on 22 December 2026, when the proposal was accepted.

- [x] Feature levels: every field in sections 5 to 9 is core or belongs to one of four features, and an instrument lists the features it uses in `requires` (sections 1, 4 and 5 to 9).
- [x] The core pitch LFO is the one XI’s auto-vibrato can store: four shapes, retriggered, from phase 0 (section 9.8).
- [x] Three core cases go beyond what XI stores, because they cost a player nothing: unpitched regions on a key range, `velocityAmount` below 1, and a `points` loop baked with other envelopes (section 9.8).
- [x] Tuning has no level and stays advisory (sections 4 and 6).
- [x] Version 0.1.0 documents: a version 1 reader may read them, working out the features each instrument uses (section 4).
- [x] Export-only work does not hold up 1.0: XRNI tuning and the checks against the target formats are deferred.
- [x] Features above the core in the reference renderer: it implements all of them (section 11).

These were settled on 23 December 2026, in the review for version 1.0.4.

- [x] The core is defined once, in section 4, as every playback value that belongs to no feature. Its closeness to XI is the reason for the choice and not the definition (sections 1 and 4).
- [x] The four features are independent and have no order. A player may implement any combination, and states which when it claims conformance (sections 4 and 11).
- [x] Skipped instruments and values from later versions: a reader does not check the inside of an instrument that requires a feature of a later version, so a later minor version can add a value, such as a new modulator type, without readers of version 1.0 rejecting the file. Regions and the document gain only new fields in a minor version (section 4). Readers of versions 1.0.0 to 1.0.2 check such an instrument and can reject the file.

These were settled on 24 December 2026, for version 2.0.0.

- [x] Names: every field and value was checked against the others. Two were out of line and are renamed, `voice.fadeout` to `voice.fadeOut` and the `tracking` source `note` to `key` (sections 1, 7 and 9.6). Nothing else changes.
- [x] Names kept as they are. The loop mode `pingpong` and the filter modes `lowpass`, `highpass` and `bandpass` are single words in common use, as in the Web Audio API, and are not split. `sustain` means an index or a pair on a `points` modulator and a level on an `adsr`, as the two kinds of envelope are usually described. `loop` is an object on a region and a pair of indices on a `points` modulator. Changing either would change more than a name.
- [x] Version 1 documents: a version 2 reader should read them, by the two renames (section 4).

**To do**

- [x] Request registration of the application ID `OSIF` with IANA. Requested on 22 December 2026.

**Written**

These needed no decision, only text, and were written on 20 December 2026.

- [x] Complete example: one whole document from start to finish (appendix A.1).
- [x] Drum break example: a break divided into regions, one key per region, a second instrument that maps a subset of the same regions, and a reversed region (appendix A.2).
- [x] Single-cycle waveform example, with the root frequency as sample rate divided by cycle length (appendix A.3).
- [x] Seek table: recommend FLAC seek points at region starts (section 3).
- [x] Padding: recommend a FLAC padding block, so the document can be edited without rewriting the file (section 3).

**Deferred to a later version**

- [ ] Confirm that IANA lists `OSIF` in its registry. Version 1.0 is released while the request is pending.
- [ ] XRNI tuning: how `tuning` is written as the Scala tuning of Renoise 3.5, and whether a map of keys to frequencies can be exact. It affects export only.
- [ ] Wavetable scanning and granular playback, as a separate optional specification. It needs a modulation target that moves the loop through the audio.
- [ ] Partial loading: let a reader skip only the regions and instruments that break a rule and load the rest of the file, instead of rejecting it whole (section 4).
- [ ] Doppler panning: pan movement combined with the pitch shift of a moving sound source.
- [ ] Source WAV data: support the extra WAV and AIFF chunks that the official `flac` tool stores in a FLAC file with `--keep-foreign-metadata`, and restores exactly when it decodes with the same option. The data wanted is loops, cue points, and ACID tempo and key. Three parts are planned:
  - Container: read those chunks from the APPLICATION blocks where `flac` puts them. `osif-pack` already keeps the blocks of a FLAC file, but packing directly from a WAV file drops its chunks and would have to store them the same way. Section 3 tells readers to ignore all other metadata blocks, so its wording needs an exception for this.
  - Command: a mode of `osif-render`, or a new extract command, that decodes the audio to a plain WAV file with the chunks restored, and verifies that the audio matches its MD5 signature and that the loop, cue, tempo and key data is there. It must not need the `flac` tool.
  - Document: the same data as source WAV data in the document’s `annotations` (section 4), under a reserved `osif.` key still to be named. Like every annotation it has no feature level and never changes playback: the loops a player uses stay in `regions`, and the tempo in `referenceTempo`.

**Deferred: to verify against the target formats**

These checks affect export only, and no exporter is specified yet, so they are deferred with it. The limits in sections 7, 8 and 10 were checked against the formats’ documentation in December 2026: ITTECH.TXT for ITI, the XM format notes by Matti Hämäläinen and the OpenMPT wiki for XI, the Renoise manual and Lua API for XRNI, and the M8 operation manual of 30 June 2023. These points could not be confirmed from those sources.

- [ ] XI: the values of the auto-vibrato shapes. The core pitch LFO of section 9.8 depends only on XI having sine, square and both ramps, which every source agrees on, and not on their numbering or which ramp is which. Whether XI has an instrument-level pan, and whether note volume always scales sample volume, which the region pan and velocity exports of sections 7 and 10.4 assume.
- [ ] ITI: the filter slope, which ITTECH.TXT does not state. The fadeout range, given as 0 to 128 in ITTECH.TXT and as 0 to 256 by later trackers.
- [ ] XRNI: the current limit on samples per instrument. The manual says any number, and a 2009 forum answer gives 255. Whether a region with only `sustainLoop` can be exact, using the loop release option.
- [ ] M8: the instrument name length, and any changes to slices, filters and modulators in firmware after June 2023. The M8 mapping stays informative.

## 13. References

**Normative**

- BCP 14: RFC 2119, *Key words for use in RFCs to Indicate Requirement Levels*, and RFC 8174, *Ambiguity of Uppercase vs Lowercase in RFC 2119 Key Words*.
- RFC 9639, *Free Lossless Audio Codec (FLAC)*. It defines the stream, the metadata blocks, STREAMINFO and its MD5 signature, and the application ID registry (section 3).
- RFC 8259, *The JavaScript Object Notation (JSON) Data Interchange Format*, and RFC 3629, *UTF-8, a transformation format of ISO 10646* (section 3).
- RFC 6901, *JavaScript Object Notation (JSON) Pointer* (section 10.6).
- *Semantic Versioning 2.0.0*, semver.org (section 4).
- *JSON Schema*, draft 2020-12, json-schema.org, in which the schema of each version is written (section 4).
- IEEE 754-2019, *IEEE Standard for Floating-Point Arithmetic* (section 4).
- *SPDX Specification*, the annex on license expressions, and the SPDX License List, spdx.org (section 4).
- *MIDI 1.0 Detailed Specification*, the MIDI Association, for key numbers (sections 5 and 6).
- Recommendation ITU-R BS.1770-5, *Algorithms to measure audio programme loudness and true-peak audio level* (section 5).

**Informative**

- D. Blackman and S. Vigna, *Scrambled Linear Pseudorandom Number Generators*, 2021, for xoshiro128\*\*. Section 9.7 defines the generator in full.
- M. Visvalingam and J. D. Whyatt, *Line generalisation by repeated elimination of points*, 1993. Section 10.5 defines the method in full.
- The descriptions of the target formats named in section 12: ITTECH.TXT, the XM format notes, the Renoise manual and the M8 operation manual.
- W3C, *QA Framework: Specification Guidelines*, 2005. The conformance classes of section 11 and the split into a core and optional features follow it. In its terms the features are modules: its levels are a nested series, and the levels of this specification are not.

## Appendix A. Examples

This appendix is informative. Each example is a real file in the repository’s `examples/` folder, with its document as a separate JSON file and a notes file for the reference renderer. The documents below are the documents in those files, and each validates against the published JSON Schema. The audio is synthesised, and its MD5 signatures are those of the stored audio.

### A.1 Complete document

`examples/glass-keys/glass-keys.osif.flac` holds a small keyboard instrument: two notes of a glassy electric piano, each sampled once and looped, mapped below and above middle C. The document uses every top-level field.

```json
{
  "format": "OSIF",
  "version": "2.0.0",
  "audio": {
    "sampleRate": 44100,
    "channels": 1,
    "bitsPerSample": 16,
    "frames": 97356,
    "md5": "848a7dee7ba6af4dd12bc3227c15bd50"
  },
  "regions": [
    {
      "id": "low",
      "name": "Glass, low",
      "start": 0,
      "end": 48720,
      "root": { "hz": 131.25 },
      "loop": { "start": 26544, "end": 48720 },
      "annotations": { "osif.loudness": { "lufs": -14.2, "peak": 0.8 } }
    },
    {
      "id": "high",
      "name": "Glass, high",
      "start": 48720,
      "end": 97356,
      "root": { "hz": 525 },
      "loop": { "start": 26460, "end": 48636 },
      "annotations": { "osif.loudness": { "lufs": -13.3, "peak": 0.757 } }
    }
  ],
  "instruments": [
    {
      "id": "glass",
      "requires": ["osif.filter", "osif.modulation", "osif.polyphony"],
      "name": "Glass Keys",
      "shortName": "GLASSKEYS",
      "volume": 0.8,
      "pan": 0,
      "keymap": [{ "keys": [0, 59], "region": "low" }, { "keys": [60, 127], "region": "high" }],
      "voice": { "maxVoices": 0, "fadeOut": { "seconds": 0.6 }, "velocityAmount": 0.8 },
      "filter": { "mode": "lowpass", "cutoff": { "hz": 4000 }, "resonance": 0.1, "slope": 12 },
      "modulators": [
        {
          "id": "amp",
          "type": "adsr",
          "target": "volume",
          "amount": 1,
          "attack": { "seconds": 0.005 },
          "decay": { "seconds": 0.8 },
          "sustain": 0.6,
          "release": { "seconds": 0.5 }
        },
        {
          "id": "vib",
          "type": "lfo",
          "target": "pitch",
          "amount": 12,
          "shape": "sine",
          "rate": { "beats": [1, 2] },
          "fadeIn": { "seconds": 0.4 }
        },
        {
          "id": "bright",
          "type": "tracking",
          "target": "cutoff",
          "amount": 2400,
          "source": "velocity",
          "in": [0, 1],
          "out": [0, 1]
        },
        { "id": "spread", "type": "random", "target": "pan", "amount": 0.15, "out": [-1, 1] }
      ],
      "seed": 2026,
      "referenceTempo": { "bpm": 120 },
      "annotations": {
        "org.example.labels": { "version": "1", "generator": "hand-labelled", "category": "keys" }
      }
    }
  ],
  "annotations": {
    "org.example.labels": { "version": "1", "generator": "hand-labelled", "notes": ["C3", "C5"] }
  },
  "meta": {
    "name": "Glass Keys",
    "author": "OSIF project",
    "license": "CC0-1.0",
    "copyright": "No rights reserved",
    "url": "https://github.com/thetanil/osif",
    "description": "Two looped samples of a synthesised glassy electric piano, split at middle C.",
    "tags": ["keys", "example"]
  },
  "extensions": { "org.example.editor": { "selectedInstrument": "glass" } }
}
```

Reading it from top to bottom:

- **`format` and `version`** identify the document. A reader of version 2 rejects a major version above 2, and reads version 1.
- **`requires`** lists the three features the instrument uses: `osif.filter` for its filter and `bright`, `osif.modulation` for `spread`, a random modulator, and `osif.polyphony` for overlapping notes. A core player skips the instrument and says why (section 4).
- **`audio`** records the decoded audio: 97,356 frames of 16-bit mono at 44.1 kHz. A reader compares every field with STREAMINFO before it uses a single frame position (section 3).
- **`regions`** cut the audio into two notes. `low` covers frames 0 to 48,720 and `high` the frames after it. Each loop runs to the end of its region, so the sound after the attack repeats for as long as the voice lasts.
- **`root`** is given in Hz. The notes were synthesised with periods of exactly 336 and 84 frames, so their frequencies are 44,100 / 336 = 131.25 Hz and 44,100 / 84 = 525 Hz, about 5.8 cents above C3 and C5. The `key` form would need a rounded `cents` value, and the `hz` form is exact. Each loop is a whole number of periods long (66 periods of 336 frames, and 264 of 84 frames), and starts once the attack has died away, so it repeats without a seam as stored (section 5).
- **`annotations`** on each region record its loudness under `osif.loudness`, and the instrument and the document each carry a labelling scheme. Removing all of them would leave playback unchanged.
- **`keymap`** maps keys 0 to 59 to `low` and keys 60 to 127 to `high`. Every key plays exactly one region.
- **`voice`** lets notes overlap (`maxVoices` 0), fades each voice out over 0.6 seconds after note-off, and lets velocity vary volume over 80% of its range, so a note at velocity 0 still sounds at 20%.
- **`filter`** is a gentle 12 dB low-pass at 4 kHz.
- **`modulators`** shape each voice. `amp` is an ADSR on volume. `vib` is a vibrato of ±12 cents with one cycle every half beat, 4 Hz at the reference tempo, faded in over 0.4 seconds. `bright` opens the filter by up to two octaves (2,400 cents) as velocity rises. `spread` places each note at a random pan between -0.15 and +0.15.
- **`seed`** fixes the random values of `spread`, so every conforming renderer places the same notes at the same pans (section 9.7).
- **`referenceTempo`** gives the tempo for the vibrato rate when the host supplies none, and the default export tempo.
- **`meta`** names and licenses the library. **`extensions`** carries an editor’s state under its own reverse-domain key, which every other reader ignores.

Exported to XI at its reference tempo of 120 BPM, the instrument keeps its two regions with their loops, its fadeout and its vibrato. `amp` is baked into the volume envelope, with its sustain as the envelope’s sustain point, and `vib` is lowered to auto-vibrato at 4 Hz. The voice limit and velocity depth are dropped, so the instrument behaves as `maxVoices` 1 and full velocity scaling. The filter is dropped, which drops `bright` with it, and `spread` is dropped because XI has no random modulation.

### A.2 Drum break

`examples/break/break.osif.flac` holds one bar of a drum break at 100 BPM, 2.4 seconds or 105,840 frames. The bar is cut into eight eighth-note slices of 13,230 frames, each starting on a hit.

```json
{
  "format": "OSIF",
  "version": "2.0.0",
  "audio": {
    "sampleRate": 44100,
    "channels": 1,
    "bitsPerSample": 16,
    "frames": 105840,
    "md5": "e8033697a77351516e6a426b83210c46"
  },
  "regions": [
    { "id": "k1", "name": "Kick 1", "start": 0, "end": 13230, "pitched": false, "oneShot": true },
    { "id": "h1", "name": "Hat 1", "start": 13230, "end": 26460, "pitched": false, "oneShot": true },
    { "id": "s1", "name": "Snare 1", "start": 26460, "end": 39690, "pitched": false, "oneShot": true },
    { "id": "h2", "name": "Hat 2", "start": 39690, "end": 52920, "pitched": false, "oneShot": true },
    { "id": "k2", "name": "Kick 2", "start": 52920, "end": 66150, "pitched": false, "oneShot": true },
    { "id": "k3", "name": "Kick 3", "start": 66150, "end": 79380, "pitched": false, "oneShot": true },
    { "id": "s2", "name": "Snare 2", "start": 79380, "end": 92610, "pitched": false, "oneShot": true },
    { "id": "h3", "name": "Hat 3", "start": 92610, "end": 105840, "pitched": false, "oneShot": true },
    {
      "id": "s1-rev",
      "name": "Snare 1, reversed",
      "start": 26460,
      "end": 39690,
      "pitched": false,
      "oneShot": true,
      "reverse": true
    }
  ],
  "instruments": [
    {
      "id": "break",
      "name": "Break, sliced",
      "shortName": "BREAK",
      "keymap": [
        { "keys": [36, 36], "region": "k1" },
        { "keys": [37, 37], "region": "h1" },
        { "keys": [38, 38], "region": "s1" },
        { "keys": [39, 39], "region": "h2" },
        { "keys": [40, 40], "region": "k2" },
        { "keys": [41, 41], "region": "k3" },
        { "keys": [42, 42], "region": "s2" },
        { "keys": [43, 43], "region": "h3" },
        { "keys": [44, 44], "region": "s1-rev" }
      ],
      "voice": { "maxVoices": 1 },
      "referenceTempo": { "bpm": 100 }
    },
    {
      "id": "kit",
      "requires": ["osif.polyphony"],
      "name": "Break kit",
      "shortName": "BREAKKIT",
      "keymap": [
        { "keys": [36, 36], "region": "k1" },
        { "keys": [37, 37], "region": "s1-rev" },
        { "keys": [38, 38], "region": "s1" },
        { "keys": [42, 42], "region": "h1" }
      ],
      "voice": { "maxVoices": 0 },
      "referenceTempo": { "bpm": 100 }
    }
  ],
  "meta": {
    "name": "Break",
    "license": "CC0-1.0",
    "description": "One bar of a synthesised drum break at 100 BPM, cut into eighth-note slices.",
    "tags": ["drums", "break", "example"]
  }
}
```

- **One key per region.** The instrument `break` maps the eight slices to keys 36 to 43 in playing order. Playing those keys on successive eighth notes at 100 BPM rebuilds the bar, and the reference renderer reproduces the stored audio frame for frame. Played in another order, the same keys rearrange the break.
- **Unpitched one-shot slices.** Every slice sets `pitched` to `false`, so it plays at its recorded pitch on whatever key maps it, and `oneShot` to `true`, so a short trigger note still plays the whole slice. Without `pitched` set to `false`, a slice would play at the default root, key 60, and key 36 would play it two octaves down.
- **Shared regions.** The instrument `kit` maps a subset of the same regions to the General MIDI drum keys: the first kick on 36, the first snare on 38 and the first hat on 42. The audio is stored once and both instruments play it.
- **A reversed region.** `s1-rev` covers the same frames as `s1` and sets `reverse`, so it plays the snare backwards, rising into the hit. It needs no second copy of the audio. Both instruments map it, on keys 44 and 37.
- **Voice limits.** `break` uses `maxVoices` 1, so each slice cuts the one before it, as a sliced break does in a tracker. `kit` uses 0, so hits ring over each other, which is the feature `osif.polyphony` and is listed in its `requires`. `break` is a core instrument and lists nothing.
- **Tempo.** `referenceTempo` records the tempo the break was played at. It has no effect on the slices, which play at their recorded speed, and serves as the export tempo and as the tempo for any modulator in beats.

Exported to XI, `break` fits in one file, since its 9 regions are within the limit of 16. Each slice is mapped to a single key, so the unpitched slices are exact. The one-shot slices are lowered to samples with no sustain point and no fadeout, which play to their end. `s1-rev` is written as a separate sample with its audio reversed. For `kit`, the voice limit of 0 is dropped as well.

### A.3 Single-cycle waveform

`examples/saw-cycle/saw-cycle.osif.flac` holds one cycle of a band-limited sawtooth, 600 frames long at 44.1 kHz, played as a simple synthesiser.

```json
{
  "format": "OSIF",
  "version": "2.0.0",
  "audio": {
    "sampleRate": 44100,
    "channels": 1,
    "bitsPerSample": 16,
    "frames": 600,
    "md5": "5a763ef630a7f087a9045905b477a5fe"
  },
  "regions": [
    {
      "id": "saw",
      "name": "Sawtooth, 32 harmonics, 600 frames",
      "start": 0,
      "end": 600,
      "root": { "hz": 73.5 },
      "loop": { "start": 0, "end": 600 }
    }
  ],
  "instruments": [
    {
      "id": "saw",
      "name": "Cycle Saw",
      "keymap": [{ "keys": [0, 127], "region": "saw" }],
      "voice": { "maxVoices": 1 },
      "modulators": [
        {
          "id": "amp",
          "type": "adsr",
          "target": "volume",
          "amount": 1,
          "attack": { "seconds": 0.01 },
          "decay": { "seconds": 0.3 },
          "sustain": 0.7,
          "release": { "seconds": 0.25 }
        },
        {
          "id": "vib",
          "type": "lfo",
          "target": "pitch",
          "amount": 15,
          "shape": "sine",
          "rate": { "hz": 5.5 },
          "fadeIn": { "seconds": 0.3 }
        }
      ]
    }
  ],
  "meta": { "name": "Cycle Saw", "license": "CC0-1.0", "tags": ["single-cycle", "example"] }
}
```

- **Root frequency.** A region that holds exactly one cycle of a waveform sounds at the sample rate divided by the cycle length: 44,100 / 600 = 73.5 Hz. The root is written in Hz because 73.5 Hz falls between keys. The nearest key, 38, is 73.42 Hz, and the `key` form would need `cents` of about 1.975.
- **Loop.** The loop covers the whole region, from 0 to 600, so the voice repeats the cycle for as long as it lasts. The waveform was generated as an exact period, so its last frame leads into its first without a seam.
- **Length.** Any cycle length works, and the root follows from it. A cycle of 2,048 frames at 44.1 kHz has a root of 21.533203125 Hz, and one of 256 frames at 48 kHz a root of 187.5 Hz.
- **Ending the voice.** The loop never ends, so something else must end the voice. Here `amp`, an ADSR on volume, has a release stage, and the voice ends when the release reaches zero. Without a release stage or `fadeOut`, the voice would end at note-off (section 7).
- **Several cycles in one file.** A collection of waveforms is stored as consecutive regions, each with its own loop, and each instrument maps the one it plays. Scanning between waveforms during a note is deferred to a later version (section 12).

How a player resamples a short cycle to other pitches, and how much aliasing it allows, is implementation-defined (section 1). This is a core instrument, so it has no `requires`, every player plays it, and it exports to XI with its region, loop, ADSR and vibrato, the ADSR baked into the volume envelope and the sine vibrato written as auto-vibrato.
