package main

import (
	"slices"
	"strings"
	"testing"
)

const (
	plistHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`
	plistFooter = "</plist>\n"
)

// plistOf wraps body, the children of the root dict, in a complete plist.
func plistOf(body string) string {
	return plistHeader + "<dict>\n" + body + "</dict>\n" + plistFooter
}

// entry is one key and its value element.
func entry(key, value string) string {
	return "\t<key>" + key + "</key>\n\t" + value + "\n"
}

func TestParsePlist(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"empty dict", "", "{}"},
		{"true", entry("a", "<true/>"), "{\n  a = true;\n}"},
		{"false", entry("a", "<false/>"), "{\n  a = false;\n}"},
		{"zero stays an integer", entry("a", "<integer>0</integer>"), "{\n  a = 0;\n}"},
		{"one stays an integer", entry("a", "<integer>1</integer>"), "{\n  a = 1;\n}"},
		{"integer", entry("a", "<integer>67</integer>"), "{\n  a = 67;\n}"},
		{"negative integer", entry("a", "<integer>-42</integer>"), "{\n  a = -42;\n}"},
		{"integer text is trimmed", entry("a", "<integer> 7\n</integer>"), "{\n  a = 7;\n}"},
		{"int64 max", entry("a", "<integer>9223372036854775807</integer>"), "{\n  a = 9223372036854775807;\n}"},
		{"int64 min becomes a float", entry("a", "<integer>-9223372036854775808</integer>"), "{\n  a = -9223372036854776000.0;\n}"},
		{"uint64 max becomes a float", entry("a", "<integer>18446744073709551615</integer>"), "{\n  a = 18446744073709552000.0;\n}"},
		{"whole real has a dot", entry("a", "<real>72</real>"), "{\n  a = 72.0;\n}"},
		{"zero real", entry("a", "<real>0.0</real>"), "{\n  a = 0.0;\n}"},
		{"long real", entry("a", "<real>816852378.81965101</real>"), "{\n  a = 816852378.819651;\n}"},
		{"negative real", entry("a", "<real>-2.75</real>"), "{\n  a = -2.75;\n}"},
		{"real with exponent", entry("a", "<real>1e+20</real>"), "{\n  a = 100000000000000000000.0;\n}"},
		{"subnormal real becomes a string", entry("a", "<real>5e-324</real>"), "{\n  a = \"5e-324\";\n}"},
		{"nan becomes a string", entry("a", "<real>nan</real>"), "{\n  a = \"nan\";\n}"},
		{"infinity becomes a string", entry("a", "<real>inf</real>"), "{\n  a = \"inf\";\n}"},
		{"real beyond float64 becomes a string", entry("a", "<real>1e999</real>"), "{\n  a = \"1e999\";\n}"},
		{"string", entry("a", "<string>hello</string>"), "{\n  a = \"hello\";\n}"},
		{"empty string element", entry("a", "<string></string>"), "{\n  a = \"\";\n}"},
		{"self-closing string", entry("a", "<string/>"), "{\n  a = \"\";\n}"},
		{"string keeps its spaces", entry("a", "<string> x </string>"), "{\n  a = \" x \";\n}"},
		{"string entities", entry("a", `<string>a"b\c &amp; &lt;d&gt;</string>`), "{\n  a = \"a\\\"b\\\\c & <d>\";\n}"},
		{"string with interpolation", entry("a", "<string>${HOME}</string>"), "{\n  a = \"\\${HOME}\";\n}"},
		{"unicode", entry("a", "<string>café 𝄞</string>"), "{\n  a = \"café 𝄞\";\n}"},
		{"private-use characters are kept when nothing is illegal", entry("a", "<string>\uE000\uE001</string>"), "{\n  a = \"\uE000\uE001\";\n}"},
		{"key with entities", entry("a &amp; b", "<true/>"), "{\n  \"a & b\" = true;\n}"},
		{"date", entry("a", "<date>2026-11-06T14:42:34Z</date>"), "{\n  a = \"2026-11-06T14:42:34Z\";\n}"},
		{"data is dropped from a dict", entry("book", "<data>\n\tYm9v\n\taw==\n\t</data>") + entry("kept", "<true/>"), "{\n  kept = true;\n}"},
		{"data is dropped from an array", entry("a", "<array><data>Ym9v</data><integer>1</integer></array>"), "{\n  a = [\n    1\n  ];\n}"},
		{"empty data is dropped", entry("a", "<data/>"), "{}"},
		{"empty dict value", entry("a", "<dict/>"), "{\n  a = {};\n}"},
		{"empty dict element", entry("a", "<dict></dict>"), "{\n  a = {};\n}"},
		{"empty array value", entry("a", "<array/>"), "{\n  a = [];\n}"},
		{"empty array element", entry("a", "<array></array>"), "{\n  a = [];\n}"},
		{"array of mixed values", entry("a", "<array><string>x</string><true/><real>1</real></array>"), "{\n  a = [\n    \"x\"\n    true\n    1.0\n  ];\n}"},
		{
			"nesting",
			entry("a", "<dict><key>b</key><array><dict><key>c</key><integer>1</integer></dict></array></dict>"),
			"{\n  a = {\n    b = [\n      {\n        c = 1;\n      }\n    ];\n  };\n}",
		},
		{
			"key order is kept",
			entry("z", "<true/>") + entry("a", "<true/>") + entry("m", "<true/>"),
			"{\n  z = true;\n  a = true;\n  m = true;\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, dropped, err := parsePlist([]byte(plistOf(tt.body)))
			if err != nil {
				t.Fatalf("parsePlist: %v", err)
			}
			if got := d.nix(0); got != tt.want {
				t.Errorf("parsePlist() = %q, want %q", got, tt.want)
			}
			if len(dropped) != 0 {
				t.Errorf("parsePlist() dropped %q, want nothing", dropped)
			}
		})
	}
}

func TestParsePlistErrors(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty input", "", "invalid plist XML"},
		{"malformed XML", plistHeader + "<dict><key>a</dict>" + plistFooter, "invalid plist XML"},
		{"unclosed plist", plistHeader + "<dict/>", "invalid plist XML"},
		{"wrong root", `<?xml version="1.0"?><dict/>`, "want <plist>"},
		{"root is not a dict", plistHeader + "<array/>" + plistFooter, "want <dict>"},
		{"empty plist", plistHeader + plistFooter, "want exactly one <dict>"},
		{"two root values", plistHeader + "<dict/><dict/>" + plistFooter, "want exactly one <dict>"},
		{"value without a key", plistOf("<true/>"), "<true> has no <key> before it"},
		{"value after a pair", plistOf(entry("a", "<true/>") + "<true/>"), "<true> has no <key> before it"},
		{"key without a value", plistOf("<key>a</key>"), `key "a" has no value`},
		{"key followed by a key", plistOf("<key>a</key><key>b</key><true/>"), `key "a" has no value`},
		{"unknown element", plistOf(entry("a", "<uid>1</uid>")), "a: unknown element <uid>"},
		{"bad integer", plistOf(entry("a", "<integer>x</integer>")), `a: bad integer "x"`},
		{"empty integer", plistOf(entry("a", "<integer/>")), `bad integer ""`},
		{"fractional integer", plistOf(entry("a", "<integer>1.5</integer>")), `bad integer "1.5"`},
		{"bad real", plistOf(entry("a", "<real>x</real>")), `a: bad real "x"`},
		{"empty real", plistOf(entry("a", "<real/>")), `bad real ""`},
		{"invalid UTF-8 is left to the decoder", plistOf(entry("a", "<string>\xff\x1a</string>")), "invalid plist XML"},
		{
			"every private-use character is taken",
			plistOf(entry("a", "<string>"+allPrivateUse()+"\x1a</string>")),
			"uses every private-use character",
		},
		{
			"nested error names the key path",
			plistOf(entry("outer", "<dict><key>inner</key><array><integer>x</integer></array></dict>")),
			`outer: inner: bad integer "x"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, _, err := parsePlist([]byte(tt.in))
			if err == nil {
				t.Fatalf("parsePlist() = %q, want an error", d.nix(0))
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to contain %q", err, tt.want)
			}
		})
	}
}

// allPrivateUse returns every rune that maskIllegal could use as a marker.
func allPrivateUse() string {
	var b strings.Builder
	for r := firstMarker; r <= lastMarker; r++ {
		b.WriteRune(r)
	}
	return b.String()
}

func TestParsePlistDropsIllegalCharacters(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    string
		dropped []string
	}{
		{
			"string in a dict",
			entry("a", "<string>x\x1ay</string>") + entry("b", "<true/>"),
			"{\n  b = true;\n}",
			[]string{"a"},
		},
		{
			"element of an array",
			entry("arr", "<array><string>ok</string><string>\x1a</string><integer>1</integer></array>"),
			"{\n  arr = [\n    \"ok\"\n    1\n  ];\n}",
			[]string{"arr[1]"},
		},
		{
			"array index counts dropped data",
			entry("arr", "<array><data>Ym9v</data><string>\x01</string></array>"),
			"{\n  arr = [];\n}",
			[]string{"arr[1]"},
		},
		{
			"key with an illegal character drops the pair",
			entry("k\x1a", "<dict><key>x</key><true/></dict>") + entry("b", "<true/>"),
			"{\n  b = true;\n}",
			[]string{"\"k\uFFFD\""},
		},
		{
			"nested path",
			entry("outer", "<dict><key>com.apple.x</key><array><string>a</string><string>\x1a</string></array></dict>"),
			"{\n  outer = {\n    \"com.apple.x\" = [\n      \"a\"\n    ];\n  };\n}",
			[]string{`outer."com.apple.x"[1]`},
		},
		{
			"date",
			entry("d", "<date>2026\x1a</date>") + entry("b", "<true/>"),
			"{\n  b = true;\n}",
			[]string{"d"},
		},
		{
			"character outside the XML range that is valid UTF-8",
			entry("a", "<string>x\uFFFEy</string>"),
			"{}",
			[]string{"a"},
		},
		{
			"several drops in document order",
			entry("a", "<string>\x02</string>") + entry("b", "<string>ok</string>") + entry("c", "<string>\x03</string>"),
			"{\n  b = \"ok\";\n}",
			[]string{"a", "c"},
		},
		{
			"a real private-use character is not mistaken for the marker",
			entry("legit", "<string>\uE000</string>") + entry("bad", "<string>\x1a</string>"),
			"{\n  legit = \"\uE000\";\n}",
			[]string{"bad"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, dropped, err := parsePlist([]byte(plistOf(tt.body)))
			if err != nil {
				t.Fatalf("parsePlist: %v", err)
			}
			if got := d.nix(0); got != tt.want {
				t.Errorf("parsePlist() = %q, want %q", got, tt.want)
			}
			if !slices.Equal(dropped, tt.dropped) {
				t.Errorf("dropped = %q, want %q", dropped, tt.dropped)
			}
		})
	}
}

func TestMaskIllegal(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		want       string
		wantMarker rune
	}{
		{"clean input is untouched", "a\tb\n", "a\tb\n", 0},
		{"illegal runes get the first free marker", "a\x1ab￾c", "abc", ''},
		{"a used marker is skipped", "\x1a", "", ''},
		{"invalid UTF-8 stays", "\xff\x1a", "\xff", ''},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, marker, err := maskIllegal([]byte(tt.in))
			if err != nil {
				t.Fatalf("maskIllegal: %v", err)
			}
			if string(got) != tt.want || marker != tt.wantMarker {
				t.Errorf("maskIllegal(%q) = %q, %q, want %q, %q", tt.in, got, marker, tt.want, tt.wantMarker)
			}
		})
	}
}
