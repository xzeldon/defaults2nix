package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseDomains(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{
			"global domain comes first",
			"com.apple.dock, com.apple.Safari ,, ",
			[]string{"NSGlobalDomain", "com.apple.dock", "com.apple.Safari"},
		},
		{
			"global domain is not repeated",
			"com.apple.dock, NSGlobalDomain",
			[]string{"NSGlobalDomain", "com.apple.dock"},
		},
		{"empty list", "", []string{"NSGlobalDomain"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDomains(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("parseDomains(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestExportArgs(t *testing.T) {
	src := defaultsSource{systemDir: "/sys/Prefs"}
	tests := []struct {
		name  string
		scope scope
		want  []string
	}{
		{"user", userScope, []string{"export", "com.apple.dock", "-"}},
		{"host", hostScope, []string{"-currentHost", "export", "com.apple.dock", "-"}},
		{"system", systemScope, []string{"export", "/sys/Prefs/com.apple.dock", "-"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := src.exportArgs(tt.scope, "com.apple.dock"); !slices.Equal(got, tt.want) {
				t.Errorf("exportArgs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSystemDomains(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.plist", ".GlobalPreferences.plist", "com.apple.apsd.launchd"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "Audio"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "Folder.plist"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := defaultsSource{systemDir: dir}.Domains(systemScope)
	if err != nil {
		t.Fatalf("Domains: %v", err)
	}
	want := []string{".GlobalPreferences", "a"}
	if !slices.Equal(got, want) {
		t.Errorf("Domains() = %q, want %q", got, want)
	}
}

func TestSystemDomainsMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if got, err := (defaultsSource{systemDir: missing}).Domains(systemScope); err == nil {
		t.Errorf("Domains() = %q, want an error", got)
	}
}

// A root-only file makes `defaults export` print an empty dict and exit 0, so
// Export has to refuse before it runs `defaults`.
func TestSystemExportUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("this test needs a non-root user: root can read a file with mode 0000")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.plist")
	if err := os.WriteFile(path, []byte("x"), 0o000); err != nil {
		t.Fatal(err)
	}

	out, err := defaultsSource{systemDir: dir}.Export(systemScope, "secret")
	if err == nil {
		t.Fatalf("Export() = %q, want an error", out)
	}
	if !os.IsPermission(err) {
		t.Errorf("Export() error = %v, want a permission error", err)
	}
}
