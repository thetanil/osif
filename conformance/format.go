package conformance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Format writes v as indented JSON, keeping any object or array whose compact
// form fits in width bytes on one line. Each control point then takes one
// line, which keeps the vectors readable and their diffs small.
func Format(v any, width int) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if err := formatValue(&out, raw, "", width); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func formatValue(w *bytes.Buffer, raw json.RawMessage, indent string, width int) error {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return err
	}
	if compact.Len()+len(indent) <= width || (raw[0] != '{' && raw[0] != '[') {
		w.Write(compact.Bytes())
		return nil
	}
	inner := indent + "  "
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	open := tok.(json.Delim)
	w.WriteString(string(open) + "\n")
	first := true
	for dec.More() {
		if !first {
			w.WriteString(",\n")
		}
		first = false
		w.WriteString(inner)
		if open == '{' {
			k, err := dec.Token()
			if err != nil {
				return err
			}
			kb, _ := json.Marshal(k.(string))
			w.Write(kb)
			w.WriteString(": ")
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		if err := formatValue(w, v, inner, width); err != nil {
			return err
		}
	}
	if _, err := dec.Token(); err != nil && err != io.EOF {
		return err
	}
	if first {
		w.Truncate(w.Len() - 1) // empty: no newline inside
	} else {
		w.WriteString("\n" + indent)
	}
	switch open {
	case '{':
		w.WriteByte('}')
	case '[':
		w.WriteByte(']')
	default:
		return fmt.Errorf("unexpected delimiter %v", open)
	}
	return nil
}
