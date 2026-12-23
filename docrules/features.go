package docrules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// The features of version 1.0 above the core (section 4, Feature levels).
const (
	FeatureSustainLoop = "osif.sustainLoop"
	FeaturePolyphony   = "osif.polyphony"
	FeatureFilter      = "osif.filter"
	FeatureModulation  = "osif.modulation"
)

var (
	knownTypes   = map[string]bool{"points": true, "ahd": true, "adsr": true, "lfo": true, "tracking": true, "random": true}
	knownTargets = map[string]bool{"volume": true, "pan": true, "pitch": true, "cutoff": true, "resonance": true, "mod.amount": true, "mod.rate": true}
)

// Features lists every feature this version defines, in name order.
var Features = []string{FeatureFilter, FeatureModulation, FeaturePolyphony, FeatureSustainLoop}

// IsFeature reports whether name is a feature this version defines.
func IsFeature(name string) bool {
	for _, f := range Features {
		if f == name {
			return true
		}
	}
	return false
}

// UnknownFeature returns the first name in requires that begins with osif. and
// is not a feature this version defines, or "" when there is none. Such a name
// comes from a later version. A reader skips the instrument and does not
// check the rest of it, because it may hold values the reader cannot judge
// (section 4, Feature levels).
func UnknownFeature(requires []string) string {
	for _, k := range requires {
		if strings.HasPrefix(k, "osif.") && !IsFeature(k) {
			return k
		}
	}
	return ""
}

// unknownFeature is UnknownFeature for an instrument as decoded JSON.
func unknownFeature(in map[string]any) string {
	reqs, _ := in["requires"].([]any)
	names := make([]string, 0, len(reqs))
	for _, rv := range reqs {
		if k, ok := rv.(string); ok {
			names = append(names, k)
		}
	}
	return UnknownFeature(names)
}

// InstrumentFeatures returns, for each instrument of the document raw in
// order, the features it uses, in name order. A core instrument has none. It
// works on documents of any version, including 0.1.0 documents, which declare
// no features (section 4, Versioning). Values with the wrong shape are left to
// the schema and add no feature. An instrument that requires a feature of a
// later version is not looked into, and has none.
func InstrumentFeatures(raw []byte) ([][]string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	regions := regionsByID(doc)
	instruments, _ := doc["instruments"].([]any)
	out := make([][]string, len(instruments))
	for i, iv := range instruments {
		in, _ := iv.(map[string]any)
		if unknownFeature(in) != "" {
			continue
		}
		out[i] = featuresUsed(in, regions)
	}
	return out, nil
}

func regionsByID(doc map[string]any) map[string]map[string]any {
	byID := map[string]map[string]any{}
	regions, _ := doc["regions"].([]any)
	for _, rv := range regions {
		r, ok := rv.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := r["id"].(string); ok {
			if _, dup := byID[id]; !dup {
				byID[id] = r
			}
		}
	}
	return byID
}

// featuresUsed applies the table of section 4 and the modulator rule of
// section 9.8 to one instrument.
func featuresUsed(in map[string]any, regions map[string]map[string]any) []string {
	used := map[string]bool{}
	if in == nil {
		return nil
	}

	keymap, _ := in["keymap"].([]any)
	for _, ev := range keymap {
		e, _ := ev.(map[string]any)
		name, _ := e["region"].(string)
		if r := regions[name]; r != nil && r["sustainLoop"] != nil {
			used[FeatureSustainLoop] = true
		}
	}

	if voice, ok := in["voice"].(map[string]any); ok {
		if mv, present := voice["maxVoices"]; present {
			if n, ok := smallInt(mv); !ok || n != 1 {
				used[FeaturePolyphony] = true
			}
		}
	}

	if f, ok := in["filter"].(map[string]any); ok {
		if mode, _ := f["mode"].(string); mode != "" && mode != "off" {
			used[FeatureFilter] = true
		}
	}

	mods, _ := in["modulators"].([]any)
	pitchLFOs := 0
	for _, mv := range mods {
		m, _ := mv.(map[string]any)
		typ, _ := m["type"].(string)
		target, _ := m["target"].(string)
		if !knownTypes[typ] || !knownTargets[target] {
			continue // the wrong shape, which the schema reports
		}
		if typ == "points" && sustainLoopPair(m["sustain"]) {
			used[FeatureSustainLoop] = true
		}
		switch {
		case target == "cutoff" || target == "resonance":
			used[FeatureFilter] = true
		case (typ == "points" || typ == "ahd" || typ == "adsr") && (target == "volume" || target == "pan"):
			// Core: XI's volume and pan envelopes.
		case typ == "lfo" && target == "pitch" && coreVibrato(m):
			pitchLFOs++
			if pitchLFOs > 1 {
				used[FeatureModulation] = true
			}
		default:
			used[FeatureModulation] = true
		}
	}

	names := make([]string, 0, len(used))
	for f := range used {
		names = append(names, f)
	}
	sort.Strings(names)
	return names
}

// coreVibrato reports whether an lfo is one XI's auto-vibrato can store: a
// sine, square or ramp shape, retriggered, from phase 0.
func coreVibrato(m map[string]any) bool {
	switch shape, _ := m["shape"].(string); shape {
	case "sine", "square", "rampUp", "rampDown":
	default:
		return false
	}
	if trig, present := m["trigger"]; present && trig != "retrigger" {
		return false
	}
	if ph, present := m["phase"]; present {
		n, ok := ph.(json.Number)
		if !ok {
			return false
		}
		r, ok := new(big.Rat).SetString(string(n))
		if !ok || r.Sign() != 0 {
			return false
		}
	}
	return true
}

// sustainLoopPair reports whether a points sustain is a pair [i, j] with
// i < j: a sustain loop rather than a sustain point.
func sustainLoopPair(v any) bool {
	pair, ok := v.([]any)
	if !ok || len(pair) != 2 {
		return false
	}
	i, ok1 := smallInt(pair[0])
	j, ok2 := smallInt(pair[1])
	return ok1 && ok2 && i < j
}

// declaredFeatures checks that an instrument's requires lists exactly the
// features it uses. Names that begin with osif. and are not features of this
// version are left alone: a reader skips them, and the schema rejects them in
// a document of this version.
func (c *checker) declaredFeatures(p string, in map[string]any, regions map[string]map[string]any) {
	declared := map[string]bool{}
	reqs, _ := in["requires"].([]any)
	for _, rv := range reqs {
		if k, ok := rv.(string); ok && IsFeature(k) {
			declared[k] = true
		}
	}
	used := featuresUsed(in, regions)
	isUsed := map[string]bool{}
	for _, f := range used {
		isUsed[f] = true
		if !declared[f] {
			c.addf(p+"/requires", "the instrument uses %s, which requires must list (section 4)", f)
		}
	}
	for i, rv := range reqs {
		if k, ok := rv.(string); ok && IsFeature(k) && !isUsed[k] {
			c.addf(fmt.Sprintf("%s/requires/%d", p, i), "lists %s, which the instrument does not use (section 4)", k)
		}
	}
}

// majorOf returns the major version of a semantic version string, or -1.
func majorOf(v any) int {
	s, ok := v.(string)
	if !ok {
		return -1
	}
	head, _, found := strings.Cut(s, ".")
	if !found {
		return -1
	}
	n, err := strconv.Atoi(head)
	if err != nil || n < 0 {
		return -1
	}
	return n
}
