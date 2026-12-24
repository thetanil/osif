// Package schema holds every published OSIF JSON Schema, embedded in the
// program, and validates documents against the one for their version.
//
// It checks the shape of a document. Package docrules checks the rules JSON
// Schema cannot express; a document conforms when both report no problems.
package schema

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"github.com/thetanil/osif/v2/docrules"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

// Latest is the version of the specification this source tree implements, and
// the version of the newest embedded schema.
const Latest = docrules.Version

//go:embed osif-*.schema.json
var files embed.FS

// versions lists the embedded schemas, oldest first.
var versions = []string{"0.1.0", "1.0.0", "1.0.1", "1.0.2", "1.0.4", Latest}

// Versions returns the versions that have an embedded schema, oldest first.
func Versions() []string { return slices.Clone(versions) }

// JSON returns the schema for a version, byte for byte as published.
func JSON(version string) ([]byte, error) {
	if !slices.Contains(versions, version) {
		return nil, fmt.Errorf("no schema for version %q: this build has %s", version, strings.Join(versions, ", "))
	}
	return files.ReadFile("osif-" + version + ".schema.json")
}

// Check validates the document raw against the schema for the version it
// names, and returns every problem found. A document without a version string
// is checked against the latest schema, which reports that. A document of a
// version this build has no schema for gets a single problem that says so.
//
// Check returns nothing for data that is not JSON, because docrules.Check
// reports that.
func Check(raw []byte) []docrules.Problem {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF"))))
	if err != nil {
		return nil
	}
	version := Latest
	if obj, ok := doc.(map[string]any); ok {
		if v, ok := obj["version"].(string); ok {
			version = v
		}
	}
	if !slices.Contains(versions, version) {
		return []docrules.Problem{{
			Path:    "/version",
			Message: fmt.Sprintf("is %q, and this build only has schemas for %s", version, strings.Join(versions, ", ")),
		}}
	}
	sch, err := compiled(version)
	if err != nil {
		// Unreachable: the tests compile every embedded schema.
		return []docrules.Problem{{Message: err.Error()}}
	}
	err = sch.Validate(doc)
	if err == nil {
		return nil
	}
	var verr *jsonschema.ValidationError
	if !errors.As(err, &verr) {
		return []docrules.Problem{{Message: err.Error()}}
	}
	return problems(verr)
}

var (
	mu    sync.Mutex
	cache = map[string]*jsonschema.Schema{}
)

func compiled(version string) (*jsonschema.Schema, error) {
	mu.Lock()
	defer mu.Unlock()
	if s := cache[version]; s != nil {
		return s, nil
	}
	raw, err := JSON(version)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	var id struct {
		ID string `json:"$id"`
	}
	if err := json.Unmarshal(raw, &id); err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	c.UseRegexpEngine(compilePattern)
	if err := c.AddResource(id.ID, doc); err != nil {
		return nil, err
	}
	s, err := c.Compile(id.ID)
	if err != nil {
		return nil, err
	}
	cache[version] = s
	return s, nil
}

// lookaheadMD5 is the md5 pattern of schemas 0.1.0 and 1.0.0. Those are
// released and cannot change, and Go's regular expressions have no lookahead,
// so md5Pattern stands in for it. Later schemas use only patterns Go compiles.
const lookaheadMD5 = `^(?!0{32}$)[0-9a-fA-F]{32}$`

// md5Pattern matches 32 hexadecimal digits that are not all zero.
type md5Pattern struct{}

var (
	hex32   = regexp.MustCompile(`^[0-9a-fA-F]{32}$`)
	zeros32 = strings.Repeat("0", 32)
)

// MatchString and String implement jsonschema.Regexp.
func (md5Pattern) MatchString(s string) bool { return hex32.MatchString(s) && s != zeros32 }
func (md5Pattern) String() string            { return lookaheadMD5 }

func compilePattern(p string) (jsonschema.Regexp, error) {
	if p == lookaheadMD5 {
		return md5Pattern{}, nil
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, err
	}
	return re, nil
}

var printer = message.NewPrinter(language.English)

// problems flattens a validation error to its innermost causes. The branches
// of an anyOf or oneOf stay together as one problem, since any of them would
// have been enough.
func problems(e *jsonschema.ValidationError) []docrules.Problem {
	var out []docrules.Problem
	add := func(p docrules.Problem) {
		// Two rules can reach the same value and report the same thing.
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	path := pointer(e.InstanceLocation)
	_, anyOf := e.ErrorKind.(*kind.AnyOf)
	_, oneOf := e.ErrorKind.(*kind.OneOf)
	switch {
	case (anyOf || oneOf) && len(e.Causes) > 0:
		var forms []string
		for _, c := range e.Causes {
			var parts []string
			for _, p := range problems(c) {
				m := p.Message
				if rel := strings.TrimPrefix(p.Path, path); rel != "" {
					m = rel + ": " + m
				}
				parts = append(parts, m)
			}
			if s := strings.Join(parts, " and "); !slices.Contains(forms, s) {
				forms = append(forms, s)
			}
		}
		add(docrules.Problem{Path: path, Message: "fits none of the allowed forms: " + strings.Join(forms, "; or ")})
	case len(e.Causes) > 0:
		for _, c := range e.Causes {
			for _, p := range problems(c) {
				add(p)
			}
		}
	default:
		msg := e.ErrorKind.LocalizedString(printer)
		if _, ok := e.ErrorKind.(*kind.Not); ok {
			_, rule, _ := strings.Cut(e.SchemaURL, "#")
			msg = fmt.Sprintf("is a value the schema excludes (the \"not\" at #%s)", rule)
		}
		add(docrules.Problem{Path: path, Message: msg})
	}
	// The validator visits object fields in random order.
	slices.SortStableFunc(out, func(a, b docrules.Problem) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.Message, b.Message))
	})
	return out
}

func pointer(tokens []string) string {
	var b strings.Builder
	for _, t := range tokens {
		b.WriteByte('/')
		b.WriteString(strings.NewReplacer("~", "~0", "/", "~1").Replace(t))
	}
	return b.String()
}
