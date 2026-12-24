// Package docrules checks the rules of the OSIF specification that JSON
// Schema cannot express: rules that compare values across objects or within
// arrays, and the string grammars the schema leaves unchecked. The list it
// implements is the one in schema/README.md, "Rules the schema cannot check".
//
// It complements the schema rather than replacing it. Run both: a document
// conforms when it validates against the JSON Schema for its version (package
// schema) and Check reports no problems. Check works on the raw JSON, so it
// does not stop at the first shape error; where a value has the wrong shape it
// skips the rules that need it and leaves that error to the schema.
//
// Every problem rejects the whole file. Check does not apply the per-object
// error scoping that section 4 lets a reader use.
package docrules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Version is the version of the specification this source tree implements.
const Version = "1.0.4"

// Problem is one broken rule, located by a JSON Pointer into the document.
type Problem struct {
	Path    string
	Message string
}

// String returns the problem as "path: message", with "/" for the document
// itself.
func (p Problem) String() string {
	if p.Path == "" {
		return "/: " + p.Message
	}
	return p.Path + ": " + p.Message
}

// StreamInfo holds the STREAMINFO values that the document's audio object must
// match (section 3).
type StreamInfo struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	Frames        int64  // samples per channel
	MD5           string // 32 hexadecimal digits
}

// Options turns on the checks that need more than the document.
type Options struct {
	// StreamInfo, when set, is compared with the document's audio object.
	StreamInfo *StreamInfo
	// Implements, when not nil, is the set of extension keys and features the
	// reader implements. Every name in an instrument's requires must be in it.
	// This is a reader rule, so it is off by default.
	Implements map[string]bool
}

// MaxDocumentSize is the hard limit on the document size in bytes (section 3):
// one FLAC metadata block less the four-byte application ID.
const MaxDocumentSize = 1<<24 - 1 - 4

// Check returns every problem it finds in the document raw. A document with no
// problems passes; any problem rejects the file.
func Check(raw []byte, opt Options) []Problem {
	c := &checker{opt: opt}
	if len(raw) > MaxDocumentSize {
		c.addf("", "document is %d bytes, more than the limit of %d", len(raw), MaxDocumentSize)
	}
	if bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		c.addf("", "document must not start with a byte order mark")
		raw = raw[3:]
	}
	if !utf8.Valid(raw) {
		c.addf("", "document is not valid UTF-8")
		return c.problems
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		c.addf("", "document is not valid JSON: %v", err)
		return c.problems
	}
	if _, err := dec.Token(); err == nil {
		c.addf("", "document has data after the top-level value")
	}
	root, ok := doc.(map[string]any)
	if !ok {
		c.addf("", "document must be a JSON object")
		return c.problems
	}
	c.document(root)
	return c.problems
}

type checker struct {
	opt      Options
	problems []Problem
	// declares is true for documents of version 1 and later, which list their
	// features in requires. A 0.1.0 document lists none (section 4).
	declares bool
}

func (c *checker) addf(path, format string, args ...any) {
	c.problems = append(c.problems, Problem{Path: path, Message: fmt.Sprintf(format, args...)})
}

func (c *checker) document(doc map[string]any) {
	audio, _ := doc["audio"].(map[string]any)
	frames, haveFrames := integer(audio["frames"])
	if c.opt.StreamInfo != nil {
		c.streamInfo(audio)
	}

	regionIDs := map[string]bool{}
	regions, _ := doc["regions"].([]any)
	firstRegion := map[string]int{}
	for i, rv := range regions {
		p := fmt.Sprintf("/regions/%d", i)
		r, ok := rv.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := r["id"].(string); ok {
			if j, dup := firstRegion[id]; dup {
				c.addf(p+"/id", "duplicate region id %q, first used by /regions/%d", id, j)
			} else {
				firstRegion[id] = i
			}
			regionIDs[id] = true
		}
		c.region(p, r, frames, haveFrames)
	}

	// Feature declarations exist from version 1.0. A 0.1.0 document declares
	// none, and a reader works its features out instead (section 4).
	c.declares = majorOf(doc["version"]) >= 1
	regionObjs := regionsByID(doc)

	instruments, _ := doc["instruments"].([]any)
	firstInst := map[string]int{}
	for i, iv := range instruments {
		p := fmt.Sprintf("/instruments/%d", i)
		in, ok := iv.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := in["id"].(string); ok {
			if j, dup := firstInst[id]; dup {
				c.addf(p+"/id", "duplicate instrument id %q, first used by /instruments/%d", id, j)
			} else {
				firstInst[id] = i
			}
		}
		if unknownFeature(in) != "" {
			// A feature of a later version: the reader skips the instrument
			// and checks only its id and requires (section 4).
			c.requires(p, in)
			continue
		}
		c.instrument(p, in, regionIDs)
		if c.declares {
			c.declaredFeatures(p, in, regionObjs)
		}
		if c.opt.Implements != nil && !c.declares {
			// A 0.1.0 document: the features it uses count as declared.
			for _, f := range featuresUsed(in, regionObjs) {
				if !c.opt.Implements[f] {
					c.addf(p, "uses %s, which this reader does not implement (worked out for a version 0.1.0 document)", f)
				}
			}
		}
	}

	if m, ok := doc["meta"].(map[string]any); ok {
		c.meta("/meta", m)
	}
}

func (c *checker) streamInfo(audio map[string]any) {
	si := c.opt.StreamInfo
	if audio == nil {
		return // missing or not an object: the schema reports it
	}
	cmp := func(field string, want uint64) {
		got, ok := integer(audio[field])
		if !ok {
			return // a shape error the schema reports
		}
		if got.Cmp(new(big.Int).SetUint64(want)) != 0 {
			c.addf("/audio/"+field, "is %s but STREAMINFO says %d", got, want)
		}
	}
	cmp("sampleRate", uint64(si.SampleRate))
	cmp("channels", uint64(si.Channels))
	cmp("bitsPerSample", uint64(si.BitsPerSample))
	cmp("frames", uint64(si.Frames))
	if md5, ok := audio["md5"].(string); ok && !strings.EqualFold(md5, si.MD5) {
		c.addf("/audio/md5", "is %s but STREAMINFO says %s", md5, si.MD5)
	}
}

func (c *checker) region(p string, r map[string]any, frames *big.Int, haveFrames bool) {
	start, okS := integer(r["start"])
	end, okE := integer(r["end"])
	if !okS || !okE {
		return
	}
	if end.Cmp(start) <= 0 {
		c.addf(p+"/end", "is %s but must be greater than start (%s)", end, start)
		return
	}
	if haveFrames && end.Cmp(frames) > 0 {
		c.addf(p+"/end", "is %s but must be at most audio.frames (%s)", end, frames)
	}
	length := new(big.Int).Sub(end, start)
	for _, name := range []string{"loop", "sustainLoop"} {
		l, ok := r[name].(map[string]any)
		if !ok {
			continue
		}
		ls, okS := integer(l["start"])
		le, okE := integer(l["end"])
		if !okS || !okE {
			continue
		}
		if ls.Cmp(le) >= 0 {
			c.addf(p+"/"+name, "start (%s) must be less than end (%s)", ls, le)
		}
		if le.Cmp(length) > 0 {
			c.addf(p+"/"+name+"/end", "is %s but must be at most the region length (%s)", le, length)
		}
	}
}

// requires reports each name in an instrument's requires that the reader does
// not implement. It is a reader rule, checked only when asked.
func (c *checker) requires(p string, in map[string]any) {
	if c.opt.Implements == nil {
		return
	}
	reqs, _ := in["requires"].([]any)
	for i, rv := range reqs {
		if k, ok := rv.(string); ok && !c.opt.Implements[k] {
			c.addf(fmt.Sprintf("%s/requires/%d", p, i), "requires %q, which this reader does not implement", k)
		}
	}
}

func (c *checker) instrument(p string, in map[string]any, regionIDs map[string]bool) {
	// Keymap: low <= high, no overlaps, regions exist.
	keymap, _ := in["keymap"].([]any)
	owner := [128]int{}
	for k := range owner {
		owner[k] = -1
	}
	for i, ev := range keymap {
		kp := fmt.Sprintf("%s/keymap/%d", p, i)
		e, ok := ev.(map[string]any)
		if !ok {
			continue
		}
		if region, ok := e["region"].(string); ok && !regionIDs[region] {
			c.addf(kp+"/region", "names region %q, which does not exist", region)
		}
		keys, _ := e["keys"].([]any)
		if len(keys) != 2 {
			continue
		}
		lo, ok1 := smallInt(keys[0])
		hi, ok2 := smallInt(keys[1])
		if !ok1 || !ok2 || lo < 0 || hi > 127 {
			continue // shape and range belong to the schema
		}
		if lo > hi {
			c.addf(kp+"/keys", "low key %d is above high key %d", lo, hi)
			continue
		}
		reported := map[int]bool{}
		for k := lo; k <= hi; k++ {
			if j := owner[k]; j >= 0 {
				if !reported[j] {
					c.addf(kp+"/keys", "range %d to %d overlaps %s/keymap/%d at key %d", lo, hi, p, j, k)
					reported[j] = true
				}
				continue
			}
			owner[k] = i
		}
	}

	// Tuning: each key at most once.
	if t, ok := in["tuning"].(map[string]any); ok {
		freqs, _ := t["frequencies"].([]any)
		seen := map[int]int{}
		for i, fv := range freqs {
			f, ok := fv.(map[string]any)
			if !ok {
				continue
			}
			k, ok := smallInt(f["key"])
			if !ok {
				continue
			}
			if j, dup := seen[k]; dup {
				c.addf(fmt.Sprintf("%s/tuning/frequencies/%d/key", p, i),
					"key %d already has a frequency at %s/tuning/frequencies/%d", k, p, j)
				continue
			}
			seen[k] = i
		}
	}

	c.requires(p, in)

	// Modulators: unique ids, then references.
	mods, _ := in["modulators"].([]any)
	byID := map[string]map[string]any{}
	firstMod := map[string]int{}
	for i, mv := range mods {
		m, ok := mv.(map[string]any)
		if !ok {
			continue
		}
		id, ok := m["id"].(string)
		if !ok {
			continue
		}
		if j, dup := firstMod[id]; dup {
			c.addf(fmt.Sprintf("%s/modulators/%d/id", p, i),
				"duplicate modulator id %q, first used by %s/modulators/%d", id, p, j)
			continue
		}
		firstMod[id] = i
		byID[id] = m
	}
	for i, mv := range mods {
		m, ok := mv.(map[string]any)
		if !ok {
			continue
		}
		mp := fmt.Sprintf("%s/modulators/%d", p, i)
		c.modulatorRef(mp, m, byID)
		if t, _ := m["type"].(string); t == "points" {
			c.points(mp, m)
		}
	}
}

func (c *checker) modulatorRef(p string, m map[string]any, byID map[string]map[string]any) {
	of, ok := m["of"].(string)
	if !ok {
		return
	}
	target, _ := m["target"].(string)
	named, exists := byID[of]
	if !exists {
		c.addf(p+"/of", "names modulator %q, which does not exist in this instrument", of)
		return
	}
	if nt, _ := named["target"].(string); strings.HasPrefix(nt, "mod.") {
		c.addf(p+"/of", "names modulator %q, whose target %s is itself a mod.* target", of, nt)
	}
	if target == "mod.rate" {
		if ty, _ := named["type"].(string); ty == "tracking" || ty == "random" {
			c.addf(p+"/of", "mod.rate cannot apply to modulator %q, which is a %s modulator", of, ty)
		}
	}
}

func (c *checker) points(p string, m map[string]any) {
	pts, _ := m["points"].([]any)
	n := len(pts)
	var prev *big.Rat
	prevUnit := ""
	for i, pv := range pts {
		pt, _ := pv.(map[string]any)
		t, unit, ok := timeValue(pt["time"])
		if !ok {
			prev = nil
			continue
		}
		if prev != nil && unit == prevUnit && t.Cmp(prev) <= 0 {
			c.addf(fmt.Sprintf("%s/points/%d/time", p, i),
				"is %s %s but must be later than the previous point (%s %s)",
				ratString(t), unit, ratString(prev), unit)
		}
		prev, prevUnit = t, unit
	}

	index := func(v any) (int, bool) {
		k, ok := smallInt(v)
		return k, ok
	}
	inRange := func(k int) bool { return k >= 0 && k < n }
	switch s := m["sustain"].(type) {
	case json.Number:
		if k, ok := index(s); ok && !inRange(k) {
			c.addf(p+"/sustain", "index %d is outside points (0 to %d)", k, n-1)
		}
	case []any:
		for j, v := range s {
			if k, ok := index(v); ok && !inRange(k) {
				c.addf(fmt.Sprintf("%s/sustain/%d", p, j), "index %d is outside points (0 to %d)", k, n-1)
			}
		}
	}
	if l, ok := m["loop"].([]any); ok {
		for j, v := range l {
			if k, ok := index(v); ok && !inRange(k) {
				c.addf(fmt.Sprintf("%s/loop/%d", p, j), "index %d is outside points (0 to %d)", k, n-1)
			}
		}
		if len(l) == 2 {
			a, ok1 := index(l[0])
			b, ok2 := index(l[1])
			if ok1 && ok2 && a >= b {
				c.addf(p+"/loop", "pair [%d, %d] must have its first index below its second", a, b)
			}
		}
	}
}

func (c *checker) meta(p string, m map[string]any) {
	if lic, ok := m["license"].(string); ok && lic != "" {
		if err := ValidSPDX(lic); err != nil {
			c.addf(p+"/license", "%q is not a valid SPDX license expression: %v", lic, err)
		}
	}
	tags, _ := m["tags"].([]any)
	for i, tv := range tags {
		t, ok := tv.(string)
		if !ok {
			continue
		}
		if lower := strings.ToLower(t); lower != t {
			c.addf(fmt.Sprintf("%s/tags/%d", p, i), "%q must be lowercase (%q)", t, lower)
		}
	}
	if u, ok := m["url"].(string); ok {
		if parsed, err := url.Parse(u); err != nil {
			c.addf(p+"/url", "%q is not a URI: %v", u, err)
		} else if parsed.Scheme == "" {
			c.addf(p+"/url", "%q is not a URI: it has no scheme", u)
		}
	}
}

// integer returns v as an integer if it is a JSON number with no fractional
// part.
func integer(v any) (*big.Int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(string(n))
	if !ok || !r.IsInt() {
		return nil, false
	}
	return r.Num(), true
}

// smallInt returns v as an int if it is an integer that fits.
func smallInt(v any) (int, bool) {
	b, ok := integer(v)
	if !ok || !b.IsInt64() {
		return 0, false
	}
	x := b.Int64()
	if int64(int(x)) != x {
		return 0, false
	}
	return int(x), true
}

// timeValue returns a time value exactly, with its unit: seconds or beats.
func timeValue(v any) (*big.Rat, string, bool) {
	t, ok := v.(map[string]any)
	if !ok {
		return nil, "", false
	}
	if s, ok := t["seconds"].(json.Number); ok {
		r, ok := new(big.Rat).SetString(string(s))
		return r, "seconds", ok
	}
	if b, ok := t["beats"].([]any); ok && len(b) == 2 {
		num, ok1 := integer(b[0])
		den, ok2 := integer(b[1])
		if !ok1 || !ok2 || den.Sign() <= 0 {
			return nil, "", false
		}
		return new(big.Rat).SetFrac(num, den), "beats", true
	}
	return nil, "", false
}

func ratString(r *big.Rat) string {
	if r.IsInt() {
		return r.Num().String()
	}
	return r.RatString()
}
