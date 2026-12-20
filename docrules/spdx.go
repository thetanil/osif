package docrules

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The SPDX license and exception identifiers, one per line, from SPDX License
// List 3.28.0 (https://github.com/spdx/license-list-data, tag v3.28.0). The
// lists include deprecated identifiers, which are still valid in expressions.
//
//go:embed spdx-licenses.txt
var spdxLicenseList string

//go:embed spdx-exceptions.txt
var spdxExceptionList string

// SPDXListVersion is the version of the SPDX License List embedded here.
const SPDXListVersion = "3.28.0"

var spdxLicenses, spdxExceptions = lowerSet(spdxLicenseList), lowerSet(spdxExceptionList)

func lowerSet(list string) map[string]bool {
	m := map[string]bool{}
	for _, id := range strings.Fields(list) {
		m[strings.ToLower(id)] = true
	}
	return m
}

var (
	idString     = `[A-Za-z0-9.-]+`
	licenseRef   = regexp.MustCompile(`^(DocumentRef-` + idString + `:)?LicenseRef-` + idString + `$`)
	additionRef  = regexp.MustCompile(`^(DocumentRef-` + idString + `:)?AdditionRef-` + idString + `$`)
	idStringOnly = regexp.MustCompile(`^` + idString + `$`)
)

// ValidSPDX reports whether s is a valid SPDX license expression (SPDX
// specification, annex D): license identifiers from the SPDX License List or
// LicenseRef- references, an optional "+" suffix, WITH exceptions, AND, OR and
// parentheses. Identifiers match without regard to case, and operators must be
// all upper case or all lower case.
func ValidSPDX(s string) error {
	toks, err := spdxTokens(s)
	if err != nil {
		return err
	}
	if len(toks) == 0 {
		return errors.New("expression is empty")
	}
	p := &spdxParser{toks: toks}
	if err := p.or(); err != nil {
		return err
	}
	if p.pos < len(p.toks) {
		return fmt.Errorf("unexpected %q", p.toks[p.pos])
	}
	return nil
}

func spdxTokens(s string) ([]string, error) {
	var toks []string
	cur := strings.Builder{}
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			flush()
		case r == '(' || r == ')':
			flush()
			toks = append(toks, string(r))
		case r < 0x21 || r > 0x7e:
			return nil, fmt.Errorf("character %q is not allowed", r)
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return toks, nil
}

type spdxParser struct {
	toks []string
	pos  int
}

func (p *spdxParser) peekOp(op string) bool {
	if p.pos >= len(p.toks) {
		return false
	}
	t := p.toks[p.pos]
	return t == op || t == strings.ToLower(op)
}

func (p *spdxParser) or() error {
	if err := p.and(); err != nil {
		return err
	}
	for p.peekOp("OR") {
		p.pos++
		if err := p.and(); err != nil {
			return err
		}
	}
	return nil
}

func (p *spdxParser) and() error {
	if err := p.term(); err != nil {
		return err
	}
	for p.peekOp("AND") {
		p.pos++
		if err := p.term(); err != nil {
			return err
		}
	}
	return nil
}

func (p *spdxParser) term() error {
	if p.pos >= len(p.toks) {
		return errors.New("expression ends where a license was expected")
	}
	if p.toks[p.pos] == "(" {
		p.pos++
		if err := p.or(); err != nil {
			return err
		}
		if p.pos >= len(p.toks) || p.toks[p.pos] != ")" {
			return errors.New("missing )")
		}
		p.pos++
		return nil
	}
	if err := p.license(p.toks[p.pos]); err != nil {
		return err
	}
	p.pos++
	if p.peekOp("WITH") {
		p.pos++
		if p.pos >= len(p.toks) {
			return errors.New("WITH must be followed by an exception")
		}
		e := p.toks[p.pos]
		if !spdxExceptions[strings.ToLower(e)] && !additionRef.MatchString(e) {
			return fmt.Errorf("%q is not an SPDX license exception", e)
		}
		p.pos++
	}
	return nil
}

func (p *spdxParser) license(t string) error {
	switch {
	case t == ")":
		return errors.New("unexpected )")
	case isSPDXOperator(t):
		return fmt.Errorf("unexpected %q where a license was expected", t)
	case licenseRef.MatchString(t):
		return nil
	}
	id := strings.TrimSuffix(t, "+")
	if !idStringOnly.MatchString(id) {
		return fmt.Errorf("%q is not a license identifier", t)
	}
	if !spdxLicenses[strings.ToLower(id)] {
		return fmt.Errorf("%q is not on the SPDX License List; use LicenseRef- for other licenses", id)
	}
	return nil
}

func isSPDXOperator(t string) bool {
	switch t {
	case "AND", "OR", "WITH", "and", "or", "with":
		return true
	}
	return false
}
