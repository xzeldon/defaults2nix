package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// scope selects which preferences a domain is read from.
type scope int

const (
	userScope   scope = iota // the current user's preferences
	hostScope                // ByHost preferences for this Mac (-currentHost)
	systemScope              // system preferences (-system)
)

// globalDomain is not listed by `defaults domains`, but it can be exported.
const globalDomain = "NSGlobalDomain"

// source is where preferences come from.
type source interface {
	Domains(s scope) ([]string, error)
	// Export returns one domain as an XML property list. An error names what
	// failed: the domain, the file or the command.
	Export(s scope, domain string) ([]byte, error)
}

// defaultsSource runs the macOS `defaults` command.
type defaultsSource struct {
	// systemDir holds the system preference files, /Library/Preferences.
	systemDir string
}

func (d defaultsSource) Domains(s scope) ([]string, error) {
	if s == systemScope {
		return systemDomains(d.systemDir)
	}
	args := []string{"domains"}
	if s == hostScope {
		args = []string{"-currentHost", "domains"}
	}
	out, err := readDefaults(args...)
	if err != nil {
		return nil, err
	}
	return parseDomains(string(out)), nil
}

func (d defaultsSource) Export(s scope, domain string) ([]byte, error) {
	if s == systemScope {
		// Without root, `defaults` prints an empty dict for a file it cannot read.
		if err := checkReadable(filepath.Join(d.systemDir, domain+systemExt)); err != nil {
			return nil, err
		}
	}
	return readDefaults(d.exportArgs(s, domain)...)
}

// exportArgs returns the `defaults` arguments that print domain as a plist.
func (d defaultsSource) exportArgs(s scope, domain string) []string {
	switch s {
	case hostScope:
		return []string{"-currentHost", "export", domain, "-"}
	case systemScope:
		return []string{"export", filepath.Join(d.systemDir, domain), "-"}
	}
	return []string{"export", domain, "-"}
}

// parseDomains reads the comma-separated list printed by `defaults domains`
// and puts NSGlobalDomain, which the list leaves out, first.
func parseDomains(out string) []string {
	domains := []string{globalDomain}
	for _, domain := range strings.Split(out, ",") {
		if domain = strings.TrimSpace(domain); domain != "" && domain != globalDomain {
			domains = append(domains, domain)
		}
	}
	return domains
}

const systemExt = ".plist"

// systemDomains lists the plist files in dir. A domain is a file name without
// the extension, which is how `defaults` takes a path.
func systemDomains(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var domains []string
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), systemExt); ok && entry.Type().IsRegular() {
			domains = append(domains, name)
		}
	}
	return domains, nil
}

func checkReadable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

func readDefaults(args ...string) ([]byte, error) {
	out, err := exec.Command("defaults", args...).Output()
	if err == nil {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if message := strings.TrimSpace(string(exit.Stderr)); message != "" {
			return nil, fmt.Errorf("defaults %s: %s", strings.Join(args, " "), message)
		}
	}
	return nil, fmt.Errorf("defaults %s: %w", strings.Join(args, " "), err)
}
