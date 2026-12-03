package scpt

import (
	"fmt"
	"strings"
	"sync"
)

// osadecompile prints a script differently on different versions of macOS,
// because the versions ship different applications and dictionaries. These
// tables come from comparing osadecompile's output for the same 12,107
// scripts on macOS 12, 13, 14, 15, 26, and 27 (see docs/applescript/testing.md).
//
// scriptview has two modes. It can imitate osadecompile on one version of
// macOS: on a Mac, by default, the Mac it runs on, with its applications. Or
// it can print the best source it can, which it does by default elsewhere:
// every application by its name, with every dictionary that scriptview has.

// MacOSVersions lists the major versions of macOS that scriptview can
// imitate, oldest first.
var MacOSVersions = []int{12, 13, 14, 15, 26, 27}

// newestDicts is the version whose dictionaries terms.tsv holds, which the
// best mode follows where the versions differ.
const newestDicts = 26

var (
	// macOS is the major version whose osadecompile scriptview imitates, or
	// 0 for the best mode.
	macOS = 0
	// hostLookups is whether scriptview asks this Mac which applications are
	// installed, as osadecompile does. It is off when a version is chosen,
	// which imitates a new install of that version.
	hostLookups = false
	// hostApps holds the applications that a lookup found on this Mac.
	hostApps   = map[string]bool{}
	hostAppsMu sync.Mutex
)

func init() {
	if v := hostMacOS(); v != 0 {
		macOS, hostLookups = nearestMacOS(v), true
	}
	applyMacOS()
}

// SetMacOS makes scriptview print scripts as osadecompile does on a new
// install of macOS version v, such as 14 or 26, whatever Mac it runs on.
// It affects every script read afterward.
func SetMacOS(v int) error {
	for _, m := range MacOSVersions {
		if m == v {
			macOS, hostLookups = v, false
			applyMacOS()
			return nil
		}
	}
	return fmt.Errorf("unknown macOS version %d (scriptview knows %s)", v, versionList())
}

// SetBest makes scriptview print the best source it can, instead of
// imitating osadecompile: every application by its name, with the terms of
// every dictionary that scriptview has. It affects every script read
// afterward.
func SetBest() {
	macOS, hostLookups = 0, false
	applyMacOS()
}

// MacOS returns the major version that scriptview imitates, or 0 in the
// best mode.
func MacOS() int { return macOS }

// MacOSByName returns the major version that name gives, such as 14 for
// "14", "14.5", or "sonoma".
func MacOSByName(name string) (int, bool) {
	names := map[string]int{"monterey": 12, "ventura": 13, "sonoma": 14, "sequoia": 15, "tahoe": 26}
	if v, ok := names[strings.ToLower(name)]; ok {
		return v, true
	}
	major, _, _ := strings.Cut(name, ".")
	var v int
	if _, err := fmt.Sscanf(major, "%d", &v); err != nil || fmt.Sprint(v) != major {
		return 0, false
	}
	return v, true
}

func versionList() string {
	s := make([]string, len(MacOSVersions))
	for i, v := range MacOSVersions {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, ", ")
}

// nearestMacOS returns the known version closest to v from below, or the
// oldest one.
func nearestMacOS(v int) int {
	best := MacOSVersions[0]
	for _, m := range MacOSVersions {
		if m <= v {
			best = m
		}
	}
	return best
}

// dictVersion is the version whose dictionaries apply: the one imitated, or
// the newest in the best mode.
func dictVersion() int {
	if macOS == 0 {
		return newestDicts
	}
	return macOS
}

// appSearchFound records that a lookup found the application name on this Mac.
func appSearchFound(name string) {
	hostAppsMu.Lock()
	hostApps[name] = true
	hostAppsMu.Unlock()
}

func hostFound(name string) bool {
	hostAppsMu.Lock()
	defer hostAppsMu.Unlock()
	return hostApps[name]
}

// span is a range of major versions; to is 0 for no upper bound.
type span struct{ from, to int }

func (s span) has(v int) bool { return v >= s.from && (s.to == 0 || v <= s.to) }

// appSpans gives the versions of macOS on which osadecompile finds an
// application that a new install may lack. Other applications are found
// when terms.tsv lists them as shipping with macOS.
var appSpans = map[string]span{
	"System Preferences":      {0, 12},
	"System Settings":         {13, 0},
	"AirDrop":                 {14, 0},
	"Print Center":            {14, 0},
	"Help Viewer":             {14, 14},
	"SpeechRecognitionServer": {0, 26},
}

// renames maps former application names to the applications that macOS
// finds in their place, on the versions where it does.
var renames = map[string]struct {
	to string
	span
}{
	"System Preferences": {"System Settings", span{13, 26}},
	"Address Book":       {"Contacts", span{0, 0}},
	"iCal":               {"Calendar", span{0, 0}},
	"AppleScript Editor": {"Script Editor", span{0, 0}},
}

// sharedDicts maps applications to the newer applications whose dictionary
// they have: System Preferences had System Settings' panes and anchors.
var sharedDicts = map[string]string{"System Preferences": "System Settings"}

// renamedApp returns the application that macOS finds for the former name
// name, if it finds one on the version imitated. The best mode keeps the
// name that the script uses.
func renamedApp(name string) (string, bool) {
	r, ok := renames[name]
	if !ok || macOS == 0 || !r.has(macOS) {
		return "", false
	}
	return r.to, true
}

// dictName returns the scope whose dictionary the application name has.
func dictName(name string) string {
	if r, ok := renames[name]; ok {
		return r.to
	}
	if shared, ok := sharedDicts[name]; ok {
		return shared
	}
	return name
}

// appPresent reports whether osadecompile finds the application name, given
// without .app: one that ships with the version imitated, or one that a
// lookup found on this Mac. In the best mode every application is present.
func appPresent(name string) bool {
	if macOS == 0 {
		return true
	}
	if s, ok := appSpans[name]; ok {
		return s.has(macOS) || hostFound(name)
	}
	return terms.systemApps[strings.ToLower(name)] || hostFound(name)
}

// codeSpans gives the versions on which a creator code still finds its
// application: macOS 27 no longer finds System Settings by sprf.
var codeSpans = map[string]span{"sprf": {0, 26}}

// bundleScope returns the application that a bundle ID or creator code
// names, on the version imitated: com.apple.systempreferences is System
// Preferences up to macOS 12.
func bundleScope(id string) string {
	if s, ok := codeSpans[strings.ToLower(id)]; ok && macOS != 0 && !s.has(macOS) {
		return ""
	}
	scope := terms.bundleScopes[strings.ToLower(id)]
	for old, shared := range sharedDicts {
		if shared == scope && !appPresent(scope) && appPresent(old) {
			return old
		}
	}
	return scope
}

// applyMacOS adjusts the dictionaries to the version imitated.
func applyMacOS() {
	v := dictVersion()
	set := func(scope, code, old, new string, last int) {
		d := terms.dicts[scope]
		if d == nil {
			return
		}
		if v <= last {
			d.props[code] = old
		} else {
			d.props[code] = new
		}
		d.words = nil
	}
	// Music called favorites "loved" until macOS 14.
	set("Music", "pLov", "loved", "favorited", 13)
	set("Music", "pALv", "album loved", "album favorited", 13)
	// System Preferences had a preferences window, not a settings window.
	set("System Settings", "xppw", "preferences window", "settings window", 12)
}

// dateSpace is the space before AM or PM in a date literal: a narrow
// no-break space from macOS 14 on, as the system's date format has it.
func dateSpace() string {
	if dictVersion() <= 13 {
		return " "
	}
	return " "
}
