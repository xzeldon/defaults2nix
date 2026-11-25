package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// node is one XML element with its text and child elements.
type node struct {
	XMLName xml.Name
	Text    string `xml:",chardata"`
	Nodes   []node `xml:",any"`
}

// firstMarker is the first rune maskIllegal tries as a marker.
const firstMarker = '\uE000'

// lastMarker is the last private-use rune.
const lastMarker = '\uF8FF'

// reader converts one plist and records the values it dropped because their
// text held characters that XML 1.0 cannot hold.
type reader struct {
	// marker stands for each illegal character, or is 0 when there were none.
	marker rune
	// dropped holds the path of each dropped value, in document order.
	dropped []string
}

// parsePlist reads the XML property list that `defaults export` prints. Its
// root is always a dict. The paths of the string, date and key values that held
// illegal characters are returned: they are left out of the dict.
func parsePlist(data []byte) (dict, []string, error) {
	data, marker, err := maskIllegal(data)
	if err != nil {
		return nil, nil, err
	}
	var root node
	if err := xml.Unmarshal(data, &root); err != nil {
		return nil, nil, fmt.Errorf("invalid plist XML: %w", err)
	}
	if root.XMLName.Local != "plist" {
		return nil, nil, fmt.Errorf("the root element is <%s>, want <plist>", root.XMLName.Local)
	}
	if len(root.Nodes) != 1 {
		return nil, nil, fmt.Errorf("<plist> holds %d values, want exactly one <dict>", len(root.Nodes))
	}
	if name := root.Nodes[0].XMLName.Local; name != "dict" {
		return nil, nil, fmt.Errorf("the plist value is <%s>, want <dict>", name)
	}
	r := reader{marker: marker}
	d, err := r.dict(root.Nodes[0], "")
	if err != nil {
		return nil, nil, err
	}
	return d, r.dropped, nil
}

// maskIllegal replaces each rune that XML 1.0 cannot hold with a marker rune.
// `defaults` writes such runes into strings as they are, and the XML decoder
// would reject the whole document. The marker is the first private-use rune
// that the input does not use, so no real character is taken for it. Without
// illegal runes the input comes back as it is and the marker is 0. A byte that
// is not UTF-8 decodes as U+FFFD, so it stays: the decoder reports it.
func maskIllegal(data []byte) ([]byte, rune, error) {
	var illegal bool
	used := map[rune]bool{}
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		switch {
		case !isXMLChar(r):
			illegal = true
		case firstMarker <= r && r <= lastMarker:
			used[r] = true
		}
		i += size
	}
	if !illegal {
		return data, 0, nil
	}
	marker := firstMarker
	for used[marker] {
		marker++
	}
	if marker > lastMarker {
		return nil, 0, errors.New("the plist has illegal characters and uses every private-use character, so they cannot be marked")
	}
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if isXMLChar(r) {
			out = append(out, data[i:i+size]...)
		} else {
			out = utf8.AppendRune(out, marker)
		}
		i += size
	}
	return out, marker, nil
}

// isXMLChar reports whether XML 1.0 allows r in text, as the decoder checks it.
func isXMLChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		0x20 <= r && r <= 0xD7FF ||
		0xE000 <= r && r <= 0xFFFD ||
		0x10000 <= r && r <= 0x10FFFF
}

// marked reports whether text holds the marker.
func (r *reader) marked(text string) bool {
	return r.marker != 0 && strings.ContainsRune(text, r.marker)
}

// drop records the path of a dropped value.
func (r *reader) drop(path string) { r.dropped = append(r.dropped, path) }

// value converts the element at path. keep is false for <data>, which Nix has
// no type for, and for a string or date that held illegal characters.
func (r *reader) value(n node, path string) (v value, keep bool, err error) {
	text := strings.TrimSpace(n.Text)
	switch name := n.XMLName.Local; name {
	case "true":
		return boolean(true), true, nil
	case "false":
		return boolean(false), true, nil
	case "integer":
		v, err = parseInteger(text)
	case "real":
		v, err = parseReal(text)
	case "string":
		if r.marked(n.Text) {
			r.drop(path)
			return nil, false, nil
		}
		// Not trimmed: the spaces are part of the value.
		return str(n.Text), true, nil
	case "date":
		if r.marked(text) {
			r.drop(path)
			return nil, false, nil
		}
		return date(text), true, nil
	case "data":
		return nil, false, nil
	case "array":
		v, err = r.array(n, path)
	case "dict":
		v, err = r.dict(n, path)
	default:
		return nil, false, fmt.Errorf("unknown element <%s>", name)
	}
	return v, err == nil, err
}

func parseInteger(text string) (value, error) {
	i, err := strconv.ParseInt(text, 10, 64)
	switch {
	case err == nil && i != math.MinInt64:
		// Nix cannot parse -9223372036854775808: it reads the sign as an operator.
		return num(strconv.FormatInt(i, 10)), nil
	case err == nil || errors.Is(err, strconv.ErrRange):
		// The plist format allows integers beyond int64.
		return floatLiteral(text)
	}
	return nil, fmt.Errorf("bad integer %q", text)
}

func parseReal(text string) (value, error) {
	v, err := floatLiteral(text)
	if err != nil {
		return nil, fmt.Errorf("bad real %q", text)
	}
	return v, nil
}

// floatLiteral renders text as a Nix float. Nix has no literal for NaN,
// infinity or subnormal numbers, so those stay strings.
func floatLiteral(text string) (value, error) {
	f, err := strconv.ParseFloat(text, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return nil, err
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || isSubnormal(f) {
		return str(text), nil
	}
	return num(nixFloat(f)), nil
}

func (r *reader) array(n node, path string) (value, error) {
	out := array{}
	for i, child := range n.Nodes {
		v, keep, err := r.value(child, fmt.Sprintf("%s[%d]", path, i))
		if err != nil {
			return nil, err
		}
		if keep {
			out = append(out, v)
		}
	}
	return out, nil
}

// dict reads the alternating <key> and value children of a <dict>.
func (r *reader) dict(n node, path string) (dict, error) {
	out := dict{}
	for i := 0; i < len(n.Nodes); i += 2 {
		keyNode := n.Nodes[i]
		if keyNode.XMLName.Local != "key" {
			return nil, fmt.Errorf("<%s> has no <key> before it", keyNode.XMLName.Local)
		}
		key := keyNode.Text
		if i+1 >= len(n.Nodes) || n.Nodes[i+1].XMLName.Local == "key" {
			return nil, fmt.Errorf("key %q has no value", key)
		}
		if r.marked(key) {
			r.drop(joinPath(path, strings.ReplaceAll(key, string(r.marker), "\uFFFD")))
			continue
		}
		v, keep, err := r.value(n.Nodes[i+1], joinPath(path, key))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if keep {
			out = append(out, field{key: key, value: v})
		}
	}
	return out, nil
}

// joinPath appends the dict key to path, quoting it like the Nix output does.
func joinPath(path, key string) string {
	if path == "" {
		return attrName(key)
	}
	return path + "." + attrName(key)
}
