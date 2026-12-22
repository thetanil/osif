package schema

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestVersions checks that every published schema is listed, that each one is
// embedded unchanged, and that it accepts only documents of its own version.
func TestVersions(t *testing.T) {
	paths, _ := filepath.Glob("osif-*.schema.json")
	if len(paths) != len(versions) {
		t.Errorf("%d schema files but %d versions listed: %v", len(paths), len(versions), versions)
	}
	if versions[len(versions)-1] != Latest {
		t.Errorf("Latest is %s, not the last of %v", Latest, versions)
	}
	for _, v := range versions {
		got, err := JSON(v)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile("osif-" + v + ".schema.json")
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("%s: the embedded schema differs from the file", v)
		}
		var s struct {
			Properties struct {
				Version struct{ Const string }
			}
		}
		if err := json.Unmarshal(got, &s); err != nil {
			t.Fatal(err)
		}
		if s.Properties.Version.Const != v {
			t.Errorf("schema %s is for version %q", v, s.Properties.Version.Const)
		}
	}
	if _, err := JSON("9.9.9"); err == nil {
		t.Error("9.9.9: want an error")
	}
}

// TestPatternsCompileInGo keeps lookaheads and other syntax Go lacks out of
// the latest schema, so Go programs can use it with any validator.
func TestPatternsCompileInGo(t *testing.T) {
	raw, err := JSON(Latest)
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if p, ok := v["pattern"].(string); ok {
				n++
				if _, err := regexp.Compile(p); err != nil {
					t.Error(err)
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(doc)
	if n == 0 {
		t.Error("found no patterns")
	}
}

// TestSchemaCases runs the documents and cases of tests/, which run.py checks
// with Python's jsonschema, through the embedded schemas.
func TestSchemaCases(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			dir := filepath.Join("tests", v)
			valid := map[string][]byte{}
			paths, _ := filepath.Glob(filepath.Join(dir, "valid", "*.json"))
			for _, p := range paths {
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				valid[filepath.Base(p)] = raw
				if probs := Check(raw); len(probs) > 0 {
					t.Errorf("%s: want no problems, got %v", p, probs)
				}
			}
			raw, err := os.ReadFile(filepath.Join(dir, "invalid.json"))
			if err != nil {
				t.Fatal(err)
			}
			var cases []struct {
				Description, Base string
				Patch             []struct {
					Op, Path string
					Value    any
				}
			}
			if err := json.Unmarshal(raw, &cases); err != nil {
				t.Fatal(err)
			}
			if len(valid) == 0 || len(cases) == 0 {
				t.Fatal("no documents or no cases")
			}
			sch, err := compiled(v)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range cases {
				var doc any
				if err := json.Unmarshal(valid[c.Base], &doc); err != nil {
					t.Fatal(err)
				}
				for _, op := range c.Patch {
					doc = patch(t, doc, strings.Split(op.Path, "/")[1:], op.Op, op.Value)
				}
				// Validate against this version's schema even when the case
				// changes the document's version.
				if sch.Validate(doc) == nil {
					t.Errorf("%s: want invalid", c.Description)
				}
			}
		})
	}
}

// patch applies one JSON Patch add, replace or remove and returns the result.
func patch(t *testing.T, v any, path []string, op string, value any) any {
	t.Helper()
	key := strings.NewReplacer("~1", "/", "~0", "~").Replace(path[0])
	switch v := v.(type) {
	case map[string]any:
		switch {
		case len(path) > 1:
			v[key] = patch(t, v[key], path[1:], op, value)
		case op == "remove":
			delete(v, key)
		default:
			v[key] = value
		}
		return v
	case []any:
		i := len(v)
		if key != "-" {
			var err error
			if i, err = strconv.Atoi(key); err != nil {
				t.Fatal(err)
			}
		}
		switch {
		case len(path) > 1:
			v[i] = patch(t, v[i], path[1:], op, value)
		case op == "remove":
			return slices.Delete(v, i, i+1)
		case op == "add":
			return slices.Insert(v, i, value)
		default:
			v[i] = value
		}
		return v
	}
	t.Fatalf("cannot patch %T at %v", v, path)
	return nil
}

func TestCheckVersions(t *testing.T) {
	for _, tc := range []struct{ doc, want string }{
		{`{"version":"1.7.0"}`, `/version: is "1.7.0", and this build only has schemas for 0.1.0, 1.0.0, 1.0.1`},
		{`{"format":"OSIF"}`, "version"},
		{`[]`, "want object"},
	} {
		probs := Check([]byte(tc.doc))
		if len(probs) != 1 || !strings.Contains(probs[0].String(), tc.want) {
			t.Errorf("%s: want one problem with %q, got %v", tc.doc, tc.want, probs)
		}
	}
	if probs := Check([]byte("not json")); probs != nil {
		t.Errorf("data that is not JSON is for docrules to report, got %v", probs)
	}
}
