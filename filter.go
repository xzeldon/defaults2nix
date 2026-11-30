package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Filter drops values that are not worth keeping in a Nix configuration.
type Filter struct {
	Dates bool
	State bool
	UUIDs bool
}

// drop reports whether the field at key, or the whole value, should be dropped.
// timeKey reports that key, or a key above it, names a time.
func (f Filter) drop(key string, v value, timeKey bool) bool {
	s, isString := v.(str)
	_, isBool := v.(boolean)
	if f.Dates && isTime(v, timeKey) {
		return true
	}
	if f.State && (isUIStateKey(key) || !isBool && isCacheKey(key) || isString && isUIStateValue(string(s))) {
		return true
	}
	if f.UUIDs && (isUUIDKey(key) || isString && (isUUID(string(s)) || isHashedID(string(s)))) {
		return true
	}
	return false
}

// applyDict removes the dropped fields of d, and the dropped parts of the rest.
func (f Filter) applyDict(d dict) dict { return f.applyFields(d, false) }

// applyFields is applyDict for a dict that is below a key that names a time
// when underTimeKey is set.
func (f Filter) applyFields(d dict, underTimeKey bool) dict {
	out := make(dict, 0, len(d))
	for _, fld := range d {
		timeKey := underTimeKey || isTimestampKey(fld.key)
		if f.drop(fld.key, fld.value, timeKey) {
			continue
		}
		out = append(out, field{key: fld.key, value: f.apply(fld.value, timeKey)})
	}
	return out
}

// apply removes the dropped parts of v. underTimeKey reports that a key above
// v names a time, as in osInstalledDates = { "26.6" = 807494024.4; }.
func (f Filter) apply(v value, underTimeKey bool) value {
	switch v := v.(type) {
	case dict:
		return f.applyFields(v, underTimeKey)
	case array:
		out := make(array, 0, len(v))
		for _, elem := range v {
			if f.drop("", elem, underTimeKey) {
				continue
			}
			out = append(out, f.apply(elem, underTimeKey))
		}
		return out
	}
	return v
}

var dateLayouts = []string{
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05",
	"2006-01-02T15:04:05Z07:00",
	"2006-01-02T15:04:05",
	"2006-01-02",
	time.RFC1123,
	"01/02/2006, 15:04:05",
}

// minTimestamp is the smallest absolute number that counts as a time under a
// time key. 1e8 seconds after 2001-01-01 (Apple reference date) is 2004, after
// 1970 is 1973; milliseconds are larger still. Durations and settings such as
// PollTime = -1 or "last minute of day time range" = 1440 stay below it.
const minTimestamp = 1e8

// isTime reports whether v is a time, not a setting. timeKey reports that the
// key of v, or a key above it, names a time. The key alone never makes a bool
// or a string a time.
func isTime(v value, timeKey bool) bool {
	switch v := v.(type) {
	case date:
		return true
	case num:
		return timeKey && isTimestamp(string(v))
	case str:
		if isDateString(string(v)) {
			return true
		}
		// Epoch seconds as text, or a sentinel date such as 4001-01-01 for "never".
		_, isDate := parseDate(string(v))
		return timeKey && (isDate || isTimestamp(string(v)))
	}
	return false
}

func isTimestamp(s string) bool {
	n, err := strconv.ParseFloat(s, 64)
	return err == nil && math.Abs(n) >= minTimestamp
}

func isDateString(s string) bool {
	t, ok := parseDate(s)
	return ok && inRange(t)
}

func parseDate(s string) (time.Time, bool) {
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	// `defaults` also prints partial timestamps, e.g. 2026-08-20T15.
	if len(s) > 10 && (s[10] == 'T' || s[10] == ' ') {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func inRange(t time.Time) bool { return t.Year() >= 1900 && t.Year() <= 2100 }

var (
	uuidPattern   = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)
	hashedPattern = regexp.MustCompile(`^_[0-9a-fA-F]{32}$`)
)

func isUUID(s string) bool {
	match := uuidPattern.FindString(s)
	return match != "" && match == s
}

func isHashedID(s string) bool  { return hashedPattern.MatchString(s) }
func isUUIDKey(key string) bool { return uuidPattern.MatchString(key) }

// timestampWords match keys whose value is a time rather than a setting.
// A word matches one or more whole words of the key: "lastused" matches
// lastUsed and last_used, "date" does not match update.
var timestampWords = []string{
	"time", "times", "timestamp", "timestamps", "date", "dates", "epoch", "ts",
	"starttimestamp", "latime",
	"updated", "created", "modified", "changed",
	"lastused", "lastseen", "lastaccess", "lastconnected",
	"lastunseen", "lastvisit", "lastopen", "lastlaunch", "lastchecked",
	"accessed", "visited", "opened", "launched",
	"expiry", "expires", "expired", "expiration", "endinterval",
	"checkedat", "setat", "startedat", "endedat",
	"since", "until", "when",
}

func isTimestampKey(key string) bool {
	words := keyWords(key)
	for _, word := range timestampWords {
		if hasWords(words, word) {
			return true
		}
	}
	// lastConnected@Display:2, appDisconnected@Display:3
	if strings.Contains(key, "@") &&
		(hasWords(words, "connected") || hasWords(words, "disconnected") || hasWords(words, "seen")) {
		return true
	}
	// checkedAt, setAt, startedAt...
	return len(words) > 0 && words[len(words)-1] == "at"
}

// keyWords splits a key into lowercase words at camelCase humps, digits and
// any other character: "SUAutomaticallyUpdate" gives su, automatically, update.
func keyWords(key string) []string {
	var words []string
	var word []rune
	runes := []rune(key)
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			if len(word) > 0 {
				words = append(words, strings.ToLower(string(word)))
				word = word[:0]
			}
			continue
		}
		if len(word) > 0 {
			prev := word[len(word)-1]
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsDigit(r) != unicode.IsDigit(prev) ||
				unicode.IsUpper(r) && (unicode.IsLower(prev) || unicode.IsUpper(prev) && nextLower) {
				words = append(words, strings.ToLower(string(word)))
				word = word[:0]
			}
		}
		word = append(word, r)
	}
	if len(word) > 0 {
		words = append(words, strings.ToLower(string(word)))
	}
	return words
}

// hasWords reports whether target is the join of one or more adjacent words.
func hasWords(words []string, target string) bool {
	for i := range words {
		joined := ""
		for _, w := range words[i:] {
			joined += w
			if joined == target {
				return true
			}
			if !strings.HasPrefix(target, joined) {
				break
			}
		}
	}
	return false
}

// uiStateWords match keys that describe window and toolbar layout.
var uiStateWords = []string{
	"NSWindow Frame ",
	"NSSplitView Subview Frames ",
	"NSNavPanelExpandedSize",
	"NSNavPanelFileLastListMode",
	"NSNavPanelFileListMode",
	"NSTableView Columns ",
	"NSTableView Sort Ordering ",
	"NSTableView Supports ",
	"Column Width",
	"UserColumnSortPerTab",
	"UserColumnsPerTab",
	"TB Icon Size Mode",
	"TB Size Mode",
	"image window frame",
	"image window parent frame",
	"NSPreferencesContentSize",
	"NSToolbar Configuration",
	"ExtensionsToolbarConfiguration",
	"CropRect",
}

func isUIStateKey(key string) bool {
	for _, word := range uiStateWords {
		if strings.Contains(key, word) {
			return true
		}
	}
	return strings.HasSuffix(key, "Frame") &&
		(strings.Contains(key, "Window") || strings.Contains(key, "window"))
}

// isCacheKey matches keys of caches. A bool under such a key is a setting,
// for example WebKitPreferences.usesPageCache.
func isCacheKey(key string) bool {
	return strings.Contains(key, "cache") || strings.Contains(key, "Cache")
}

func isUIStateValue(v string) bool {
	// NSRect: {{x, y}, {width, height}}
	if strings.HasPrefix(v, "{{") && strings.HasSuffix(v, "}}") {
		return true
	}
	// NSSize: {width, height}
	if strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}") &&
		strings.Count(v, ",") == 1 && !strings.Contains(v, "=") {
		return true
	}
	// Window frame: eight numbers
	fields := strings.Fields(v)
	if len(fields) == 8 {
		allNumbers := true
		for _, field := range fields {
			if _, err := strconv.ParseFloat(field, 64); err != nil {
				allNumbers = false
				break
			}
		}
		if allNumbers {
			return true
		}
	}
	// Split view frame: six comma-separated values ending in NO or YES
	if strings.Count(v, ",") == 5 {
		trimmed := strings.TrimSpace(v)
		if strings.HasSuffix(trimmed, "NO") || strings.HasSuffix(trimmed, "YES") {
			return true
		}
	}
	return false
}
