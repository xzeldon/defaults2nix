package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSource serves plists by scope. A domain with no export is an error, like
// a domain `defaults` cannot read.
type fakeSource struct {
	domains    map[scope][]string
	exports    map[scope]map[string]string
	domainsErr error
	exportErr  error
}

func (f fakeSource) Domains(s scope) ([]string, error) {
	if f.domainsErr != nil {
		return nil, f.domainsErr
	}
	return f.domains[s], nil
}

func (f fakeSource) Export(s scope, domain string) ([]byte, error) {
	if f.exportErr != nil {
		return nil, f.exportErr
	}
	text, ok := f.exports[s][domain]
	if !ok {
		return nil, fmt.Errorf("no such domain %q", domain)
	}
	return []byte(text), nil
}

// userSource is a fakeSource with user preferences only.
func userSource(domains []string, exports map[string]string) *fakeSource {
	return &fakeSource{
		domains: map[scope][]string{userScope: domains},
		exports: map[scope]map[string]string{userScope: exports},
	}
}

var testSource = fakeSource{
	domains: map[scope][]string{
		userScope:   {"com.apple.dock", "Empty Domain", "Broken"},
		hostScope:   {"NSGlobalDomain", "com.apple.controlcenter"},
		systemScope: {"com.apple.loginwindow", "com.apple.apsd"},
	},
	exports: map[scope]map[string]string{
		userScope: {
			"com.apple.dock": plistOf(entry("autohide", "<false/>")),
			"Empty Domain":   plistOf(""),
			"Broken":         plistHeader + "<dict><key>oops",
		},
		hostScope: {
			"NSGlobalDomain":          plistOf(""),
			"com.apple.controlcenter": plistOf(entry("Battery", "<integer>6</integer>")),
		},
		// com.apple.apsd has no export: the fake refuses it like a root-only file.
		systemScope: {
			"com.apple.loginwindow": plistOf(entry("LoginwindowText", "<string>hi</string>")),
		},
	},
}

func TestRun(t *testing.T) {
	dockNix := "{\n  autohide = false;\n}\n"

	tests := []struct {
		name      string
		args      func(dir string) []string
		src       *fakeSource
		code      int
		stdout    string
		stdoutHas string
		errText   string
		files     map[string]string
	}{
		{
			name:    "no arguments",
			args:    func(string) []string { return nil },
			code:    2,
			errText: "Usage:",
		},
		{
			name:      "help",
			args:      func(string) []string { return []string{"-h"} },
			stdoutHas: "Usage:",
		},
		{
			name:    "unknown flag",
			args:    func(string) []string { return []string{"-nope"} },
			code:    2,
			errText: "flag provided but not defined",
		},
		{
			name:   "domain to stdout",
			args:   func(string) []string { return []string{"com.apple.dock"} },
			stdout: dockNix,
		},
		{
			name:  "out writes a file",
			args:  func(dir string) []string { return []string{"-out", filepath.Join(dir, "dock.nix"), "com.apple.dock"} },
			files: map[string]string{"dock.nix": dockNix},
		},
		{
			name:  "o is an alias for out",
			args:  func(dir string) []string { return []string{"-o", filepath.Join(dir, "dock.nix"), "com.apple.dock"} },
			files: map[string]string{"dock.nix": dockNix},
		},
		{
			name:   "current host reads the host scope",
			args:   func(string) []string { return []string{"-currentHost", "com.apple.controlcenter"} },
			stdout: "{\n  Battery = 6;\n}\n",
		},
		{
			name:   "system reads the system scope",
			args:   func(string) []string { return []string{"-system", "com.apple.loginwindow"} },
			stdout: "{\n  LoginwindowText = \"hi\";\n}\n",
		},
		{
			name:    "current host and system together",
			args:    func(string) []string { return []string{"-currentHost", "-system", "com.apple.dock"} },
			code:    2,
			errText: "-currentHost and -system cannot be combined",
		},
		{
			name:    "a domain is read only in the scope asked for",
			args:    func(string) []string { return []string{"-system", "com.apple.dock"} },
			code:    1,
			errText: `no such domain "com.apple.dock"`,
		},
		{
			name:   "all",
			args:   func(string) []string { return []string{"-all"} },
			stdout: "{\n  \"com.apple.dock\" = {\n    autohide = false;\n  };\n}\n",
			// The broken domain is reported with its reason; the rest is still printed.
			errText: "Warning: Broken: invalid plist XML",
		},
		{
			name:    "all counts failed and empty domains",
			args:    func(string) []string { return []string{"-all"} },
			stdout:  "{\n  \"com.apple.dock\" = {\n    autohide = false;\n  };\n}\n",
			errText: "Warning: 1 domains failed to read or parse.",
		},
		{
			name:    "all reports empty domains",
			args:    func(string) []string { return []string{"-all"} },
			stdout:  "{\n  \"com.apple.dock\" = {\n    autohide = false;\n  };\n}\n",
			errText: "Info: skipped 1 empty domains.",
		},
		{
			name:   "all with current host",
			args:   func(string) []string { return []string{"-all", "-currentHost"} },
			stdout: "{\n  \"com.apple.controlcenter\" = {\n    Battery = 6;\n  };\n}\n",
		},
		{
			name:    "all with system reports the unreadable domain",
			args:    func(string) []string { return []string{"-all", "-system"} },
			stdout:  "{\n  \"com.apple.loginwindow\" = {\n    LoginwindowText = \"hi\";\n  };\n}\n",
			errText: `Warning: no such domain "com.apple.apsd"`,
		},
		{
			name: "all keeps domains whose names look like settings",
			args: func(string) []string { return []string{"-all", "-filter", "dates"} },
			src: userSource([]string{"com.apple.FaceTime"}, map[string]string{
				"com.apple.FaceTime": plistOf(entry("UpdateDate", "<date>2026-11-06T14:42:34Z</date>") + entry("Enabled", "<true/>")),
			}),
			stdout: "{\n  \"com.apple.FaceTime\" = {\n    Enabled = true;\n  };\n}\n",
		},
		{
			name:    "all fails when no domain converts",
			args:    func(string) []string { return []string{"-all"} },
			src:     userSource([]string{"Empty Domain", "Broken"}, testSource.exports[userScope]),
			code:    1,
			errText: "no domain was converted",
		},
		{
			name:    "all takes no domain",
			args:    func(string) []string { return []string{"-all", "com.apple.dock"} },
			code:    2,
			errText: "-all and -split take no domain",
		},
		{
			name:    "all and split together",
			args:    func(string) []string { return []string{"-all", "-split"} },
			code:    2,
			errText: "cannot be combined",
		},
		{
			name:    "split needs out",
			args:    func(string) []string { return []string{"-split"} },
			code:    2,
			errText: "-out is required with -split",
		},
		{
			name:    "split out must be a directory",
			args:    func(dir string) []string { return []string{"-split", "-out", existingFile(t, dir, "file")} },
			code:    2,
			errText: "not a directory",
		},
		{
			name:    "out must be a file without split",
			args:    func(dir string) []string { return []string{"-all", "-out", dir} },
			code:    2,
			errText: "is a directory",
		},
		{
			name:    "out alone is not enough",
			args:    func(dir string) []string { return []string{"-out", filepath.Join(dir, "x.nix")} },
			code:    2,
			errText: "Usage:",
		},
		{
			name:    "unknown filter",
			args:    func(string) []string { return []string{"-filter", "nope", "com.apple.dock"} },
			code:    2,
			errText: "unknown filter",
		},
		{
			name:   "filter names are trimmed",
			args:   func(string) []string { return []string{"-filter", " dates , uuids ", "com.apple.dock"} },
			stdout: dockNix,
		},
		{
			name:    "unknown domain",
			args:    func(string) []string { return []string{"nope"} },
			code:    1,
			errText: `no such domain "nope"`,
		},
		{
			name: "a string with an illegal character is dropped with a warning",
			args: func(string) []string { return []string{"Control"} },
			src: userSource([]string{"Control"}, map[string]string{
				"Control": plistOf(entry("bad", "<string>a\x1ab</string>") + entry("kept", "<true/>")),
			}),
			stdout:  "{\n  kept = true;\n}\n",
			errText: "Warning: Control: dropped bad: illegal control character",
		},
		{
			name:    "unparseable domain",
			args:    func(string) []string { return []string{"Broken"} },
			code:    1,
			errText: "Broken: invalid plist XML",
		},
		{
			name:    "flags after the domain are rejected",
			args:    func(dir string) []string { return []string{"com.apple.dock", "-out", filepath.Join(dir, "x.nix")} },
			code:    2,
			errText: "one domain only, flags first",
		},
		{
			name:    "two domains are rejected",
			args:    func(string) []string { return []string{"com.apple.dock", "com.apple.Safari"} },
			code:    2,
			errText: "one domain only, flags first",
		},
		{
			name:    "split writes one file per domain",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			files:   map[string]string{"out/com-apple-dock.nix": dockNix},
			errText: "Wrote 1 domains",
		},
		{
			name:    "split reports empty domains",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			files:   map[string]string{"out/com-apple-dock.nix": dockNix},
			errText: "skipped 1 empty domains",
		},
		{
			name:    "split reports unreadable domains with their reason",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			errText: "Warning: Broken: invalid plist XML",
			src:     userSource([]string{"com.apple.dock", "Broken"}, testSource.exports[userScope]),
		},
		{
			name:    "split counts unreadable domains",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			errText: "Warning: 1 domains failed to read or parse.",
			src:     userSource([]string{"com.apple.dock", "Broken"}, testSource.exports[userScope]),
		},
		{
			name:    "split with system writes the system domains",
			args:    func(dir string) []string { return []string{"-split", "-system", "-out", filepath.Join(dir, "out")} },
			files:   map[string]string{"out/com-apple-loginwindow.nix": "{\n  LoginwindowText = \"hi\";\n}\n"},
			errText: `Warning: no such domain "com.apple.apsd"`,
		},
		{
			name:    "split prefers the first of two colliding names",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			errText: "both write com-apple-dock.nix",
			src: userSource(
				[]string{"com.apple.dock", "com-apple-dock"},
				map[string]string{
					"com.apple.dock": plistOf(entry("a", "<true/>")),
					"com-apple-dock": plistOf(entry("b", "<true/>")),
				},
			),
			files: map[string]string{"out/com-apple-dock.nix": "{\n  a = true;\n}\n"},
		},
		{
			name: "split reports files it could not write",
			args: func(dir string) []string {
				return []string{"-split", "-out", blockedDir(t, dir, "out", "com-apple-dock.nix")}
			},
			code:    1,
			errText: "nothing was written",
		},
		{
			name:    "split fails when every domain fails",
			args:    func(dir string) []string { return []string{"-split", "-out", filepath.Join(dir, "out")} },
			code:    1,
			errText: "Warning: Broken: invalid plist XML",
			src:     userSource([]string{"Broken"}, testSource.exports[userScope]),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			src := testSource
			if tt.src != nil {
				src = *tt.src
			}
			var stdout, stderr bytes.Buffer
			code := run(tt.args(dir), &stdout, &stderr, src)

			if code != tt.code {
				t.Errorf("run() = %d, want %d\nstderr: %s", code, tt.code, stderr.String())
			}
			if tt.stdoutHas != "" {
				if !strings.Contains(stdout.String(), tt.stdoutHas) {
					t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.stdoutHas)
				}
			} else if stdout.String() != tt.stdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.stdout)
			}
			if tt.errText != "" && !strings.Contains(stderr.String(), tt.errText) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.errText)
			}
			for name, want := range tt.files {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Errorf("%s: %v", name, err)
					continue
				}
				if string(got) != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestRunSourceErrors(t *testing.T) {
	tests := []struct {
		name string
		args func(dir string) []string
		src  fakeSource
	}{
		{"export", func(string) []string { return []string{"com.apple.dock"} }, fakeSource{exportErr: fmt.Errorf("export boom")}},
		{"all", func(string) []string { return []string{"-all"} }, fakeSource{domainsErr: fmt.Errorf("domains boom")}},
		{"split", func(dir string) []string { return []string{"-split", "-out", dir} }, fakeSource{domainsErr: fmt.Errorf("domains boom")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(tt.args(t.TempDir()), &stdout, &stderr, tt.src); code != 1 {
				t.Errorf("run() = %d, want 1", code)
			}
			if !strings.Contains(stderr.String(), "boom") {
				t.Errorf("stderr = %q, want the source error", stderr.String())
			}
		})
	}
}

// TestGolden pins the output for a fixture trimmed from `defaults export
// com.apple.dock -`, plus the typed values that make the plist format worth using.
func TestGolden(t *testing.T) {
	raw, err := os.ReadFile("testdata/defaults.plist")
	if err != nil {
		t.Fatal(err)
	}
	src := userSource([]string{"com.apple.dock"}, map[string]string{"com.apple.dock": string(raw)})
	tests := []struct {
		name   string
		golden string
		args   []string
	}{
		{"unfiltered", "testdata/defaults.nix", []string{"com.apple.dock"}},
		{"filtered", "testdata/defaults.filtered.nix", []string{"-filter", "dates,state,uuids", "com.apple.dock"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want, err := os.ReadFile(tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := run(tt.args, &stdout, &stderr, *src); code != 0 {
				t.Fatalf("run() = %d\nstderr: %s", code, stderr.String())
			}
			if stdout.String() != string(want) {
				t.Errorf("run(%q) =\n%s\nwant:\n%s", tt.args, stdout.String(), want)
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := map[string]string{
		"com.apple.Safari":        "com-apple-Safari",
		"Custom User Preferences": "Custom_User_Preferences",
		"path/to/domain":          "path_to_domain",
		"NSGlobalDomain":          "NSGlobalDomain",
		".GlobalPreferences":      "GlobalPreferences",
		"..a.b":                   "a-b",
	}
	for domain, want := range tests {
		if got := sanitizeFilename(domain); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", domain, got, want)
		}
	}
}

func existingFile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// blockedDir returns an output directory where name already exists as a directory,
// so writing that file fails.
func blockedDir(t *testing.T, dir, out, name string) string {
	t.Helper()
	path := filepath.Join(dir, out)
	if err := os.MkdirAll(filepath.Join(path, name), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
