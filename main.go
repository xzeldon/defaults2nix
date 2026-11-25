package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	if runtime.GOOS != "darwin" {
		fmt.Fprintf(os.Stderr, "Error: defaults2nix needs macOS, it reads preferences with the `defaults` command (this is %s).\n", runtime.GOOS)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, defaultsSource{systemDir: systemPreferencesDir}))
}

const systemPreferencesDir = "/Library/Preferences"

func run(args []string, stdout, stderr io.Writer, src source) int {
	fs := flag.NewFlagSet("defaults2nix", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}

	all := fs.Bool("all", false, "convert every domain")
	split := fs.Bool("split", false, "write one Nix file per domain")
	out := fs.String("out", "", "output file, or directory with -split")
	fs.StringVar(out, "o", "", "same as -out")
	currentHost := fs.Bool("currentHost", false, "read ByHost preferences for this Mac")
	system := fs.Bool("system", false, "read system preferences in "+systemPreferencesDir+"; usually needs sudo")
	filterFlag := fs.String("filter", "", "comma-separated values to drop: dates,state,uuids")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage(fs, stdout)
			return 0
		}
		usage(fs, stderr)
		return 2
	}

	sc, err := parseScope(*currentHost, *system)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	switch {
	case *all && *split:
		fmt.Fprintln(stderr, "Error: -all and -split cannot be combined.")
		return 2
	case (*all || *split) && fs.NArg() > 0:
		fmt.Fprintln(stderr, "Error: -all and -split take no domain.")
		return 2
	case *split && *out == "":
		fmt.Fprintln(stderr, "Error: -out is required with -split.")
		return 2
	case fs.NArg() > 1:
		fmt.Fprintf(stderr, "Error: unexpected argument %q; one domain only, flags first.\n", fs.Arg(1))
		return 2
	}

	filter, err := parseFilter(*filterFlag)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %v\n", err)
		return 2
	}

	if !*split && *out != "" {
		if info, err := os.Stat(*out); err == nil && info.IsDir() {
			fmt.Fprintf(stderr, "Error: %s is a directory, -out takes a file unless you also pass -split.\n", *out)
			return 2
		}
	}

	switch {
	case *split:
		return writeDomains(*out, src, sc, filter, stderr)
	case *all:
		domains, err := convertDomains(src, sc, filter, stderr)
		if err != nil {
			return fail(stderr, err)
		}
		if len(domains) == 0 {
			fmt.Fprintln(stderr, "Error: no domain was converted.")
			return 1
		}
		return output(domains.nix(0), *out, stdout, stderr)
	case fs.NArg() > 0:
		settings, err := convertDomain(src, sc, fs.Arg(0), filter, stderr)
		if err != nil {
			return fail(stderr, err)
		}
		return output(settings.nix(0), *out, stdout, stderr)
	}

	usage(fs, stderr)
	return 2
}

// convertDomain exports one domain and parses and filters its settings. It
// reports the values it had to drop on stderr.
func convertDomain(src source, sc scope, domain string, f Filter, stderr io.Writer) (dict, error) {
	data, err := src.Export(sc, domain)
	if err != nil {
		return nil, err
	}
	settings, dropped, err := parsePlist(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", domain, err)
	}
	for _, path := range dropped {
		fmt.Fprintf(stderr, "Warning: %s: dropped %s: illegal control character\n", domain, path)
	}
	return f.applyDict(settings), nil
}

// convertDomains converts every domain in scope sc and returns the settings by
// domain name. It leaves out domains with no settings and reports the domains
// that failed on stderr.
func convertDomains(src source, sc scope, f Filter, stderr io.Writer) (dict, error) {
	names, err := src.Domains(sc)
	if err != nil {
		return nil, err
	}
	var domains dict
	var skipped, failed int
	for _, name := range names {
		settings, err := convertDomain(src, sc, name, f, stderr)
		if err != nil {
			fmt.Fprintf(stderr, "Warning: %v\n", err)
			failed++
			continue
		}
		if len(settings) == 0 {
			skipped++
			continue
		}
		domains = append(domains, field{key: name, value: settings})
	}
	if skipped > 0 {
		fmt.Fprintf(stderr, "Info: skipped %d empty domains.\n", skipped)
	}
	if failed > 0 {
		fmt.Fprintf(stderr, "Warning: %d domains failed to read or parse.\n", failed)
	}
	return domains, nil
}

// output writes the Nix to out, or to stdout when out is empty.
func output(nix, out string, stdout, stderr io.Writer) int {
	if out == "" {
		fmt.Fprintln(stdout, nix)
		return 0
	}
	if err := os.WriteFile(out, []byte(nix+"\n"), 0o644); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// writeDomains writes one Nix file per domain into dir.
func writeDomains(dir string, src source, sc scope, f Filter, stderr io.Writer) int {
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		fmt.Fprintf(stderr, "Error: %s is not a directory, -split needs one.\n", dir)
		return 2
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(stderr, err)
	}
	domains, err := convertDomains(src, sc, f, stderr)
	if err != nil {
		return fail(stderr, err)
	}

	var written int
	var unwritten []string
	byFile := map[string]string{}
	for _, fld := range domains {
		name := sanitizeFilename(fld.key) + ".nix"
		if other, taken := byFile[name]; taken {
			fmt.Fprintf(stderr, "Warning: %s and %s both write %s; keeping %s.\n", other, fld.key, name, other)
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(fld.value.nix(0)+"\n"), 0o644); err != nil {
			fmt.Fprintf(stderr, "Warning: %v\n", err)
			unwritten = append(unwritten, fld.key)
			continue
		}
		byFile[name] = fld.key
		written++
	}

	if len(unwritten) > 0 {
		fmt.Fprintf(stderr, "Warning: %d domains could not be written: %s\n", len(unwritten), strings.Join(unwritten, ", "))
	}
	if written == 0 {
		fmt.Fprintf(stderr, "Error: nothing was written to %s.\n", dir)
		return 1
	}
	fmt.Fprintf(stderr, "Wrote %d domains to %s\n", written, dir)
	return 0
}

// parseScope turns the -currentHost and -system flags into a scope.
func parseScope(currentHost, system bool) (scope, error) {
	switch {
	case currentHost && system:
		return userScope, errors.New("-currentHost and -system cannot be combined")
	case currentHost:
		return hostScope, nil
	case system:
		return systemScope, nil
	}
	return userScope, nil
}

func parseFilter(names string) (Filter, error) {
	var f Filter
	for _, name := range strings.Split(names, ",") {
		switch strings.TrimSpace(strings.ToLower(name)) {
		case "":
		case "dates":
			f.Dates = true
		case "state":
			f.State = true
		case "uuids":
			f.UUIDs = true
		default:
			return Filter{}, fmt.Errorf("unknown filter %q (want dates, state or uuids)", name)
		}
	}
	return f, nil
}

// sanitizeFilename turns a domain into a file name. Leading dots go first, so
// the file is not hidden: the system domain .GlobalPreferences is a real case.
func sanitizeFilename(domain string) string {
	name := strings.ReplaceAll(strings.TrimLeft(domain, "."), ".", "-")
	name = strings.ReplaceAll(name, " ", "_")
	return strings.ReplaceAll(name, "/", "_")
}

func usage(fs *flag.FlagSet, w io.Writer) {
	fs.SetOutput(w)
	fmt.Fprintf(w, "Usage: %s [flags] [domain]\n\n", fs.Name())
	fmt.Fprintln(w, "Convert macOS `defaults` output to Nix.")
	fmt.Fprintln(w, "\nFlags:")
	fs.PrintDefaults()
	fmt.Fprintln(w, "\nExamples:")
	fmt.Fprintln(w, "  defaults2nix com.apple.Safari")
	fmt.Fprintln(w, "  defaults2nix -out safari.nix com.apple.Safari")
	fmt.Fprintln(w, "  defaults2nix -currentHost com.apple.controlcenter")
	fmt.Fprintln(w, "  defaults2nix -all -filter dates,state,uuids -out clean.nix")
	fmt.Fprintln(w, "  defaults2nix -split -filter dates,state,uuids -o dump/user")
	fmt.Fprintln(w, "  defaults2nix -currentHost -split -filter dates,state,uuids -o dump/byhost")
	fmt.Fprintln(w, "  sudo defaults2nix -system -split -o dump/system")
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "Error: %v\n", err)
	return 1
}
