package automator

import (
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// decodePlist reads an XML property list into maps, slices, strings,
// integers, floats, booleans, and byte slices. Dates stay strings.
func decodePlist(data []byte) (any, error) {
	d := xml.NewDecoder(strings.NewReader(hideControls(string(data))))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("not a property list: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			if se.Name.Local != "plist" {
				return nil, errors.New("not a property list")
			}
			return plistValue(d, nil)
		}
	}
}

// plistValue reads the next value. With start set, the value's start
// element was already read.
func plistValue(d *xml.Decoder, start *xml.StartElement) (any, error) {
	for start == nil {
		tok, err := d.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			start = &t
		case xml.EndElement:
			return nil, io.EOF // the end of the enclosing element
		}
	}
	switch start.Name.Local {
	case "dict":
		m := map[string]any{}
		for {
			key, err := plistKey(d)
			if errors.Is(err, io.EOF) {
				return m, nil
			}
			if err != nil {
				return nil, err
			}
			v, err := plistValue(d, nil)
			if err != nil {
				return nil, err
			}
			m[key] = v
		}
	case "array":
		var list []any
		for {
			v, err := plistValue(d, nil)
			if errors.Is(err, io.EOF) {
				return list, nil
			}
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case "true", "false":
		if err := d.Skip(); err != nil {
			return nil, err
		}
		return start.Name.Local == "true", nil
	}
	var text string
	if err := d.DecodeElement(&text, start); err != nil {
		return nil, err
	}
	switch start.Name.Local {
	case "string", "date":
		return showControls(text), nil
	case "integer":
		if n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil {
			return n, nil
		}
		return text, nil // a hand-edited file: <integer>2.10</integer>
	case "real":
		return strconv.ParseFloat(strings.TrimSpace(text), 64)
	case "data":
		return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(text), ""))
	}
	return nil, fmt.Errorf("unknown property list element <%s>", start.Name.Local)
}

// plistKey reads a dictionary's next key, or io.EOF at the dictionary's end.
func plistKey(d *xml.Decoder) (string, error) {
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local != "key" {
				return "", fmt.Errorf("expected <key>, found <%s>", t.Name.Local)
			}
			var key string
			err := d.DecodeElement(&key, &t)
			return key, err
		case xml.EndElement:
			return "", io.EOF
		}
	}
}

// controlBase is where hideControls puts the control characters that XML
// doesn't allow but some workflows hold, such as U+0010 in a title: in a
// private-use block of Unicode, which property lists don't use.
const controlBase = 0xF0000

// hideControls replaces each control character that XML forbids with a
// private-use character, so that the XML parses.
func hideControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return controlBase + r
		}
		return r
	}, s)
}

// showControls undoes hideControls.
func showControls(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= controlBase && r < controlBase+0x20 {
			return r - controlBase
		}
		return r
	}, s)
}
