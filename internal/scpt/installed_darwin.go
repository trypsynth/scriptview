package scpt

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// On a Mac, scriptview reads the dictionaries of the applications installed
// there, for the applications whose dictionaries it doesn't carry.

var (
	installedMu    sync.Mutex
	installedDicts = map[string]*dict{}
	installedIDs   = map[string]string{}
)

// installedDict returns the dictionary of the installed application name,
// or nil when it isn't installed or has none.
func installedDict(name string) *dict {
	installedMu.Lock()
	defer installedMu.Unlock()
	if d, ok := installedDicts[name]; ok {
		return d
	}
	var d *dict
	if path := findApp(name); path != "" {
		if data, native := appSdef(path); data != nil {
			if ts, err := SdefTerms(data, true); err == nil {
				if native {
					ts = append(ts, SdefTypeNames...)
				}
				d = dictFromSdef(ts)
			}
		}
	}
	installedDicts[name] = d
	return d
}

// appSdef returns the scripting definition of the application at path: the
// .sdef file that its Info.plist names, with native true, or else what the
// sdef tool makes of its older dictionary, which needs Xcode.
func appSdef(path string) (data []byte, native bool) {
	res := filepath.Join(path, "Contents", "Resources")
	if out, err := exec.Command("plutil", "-extract", "OSAScriptingDefinition", "raw", "-o", "-",
		filepath.Join(path, "Contents", "Info.plist")).Output(); err == nil {
		name := strings.TrimSpace(string(out))
		for _, f := range []string{name, name + ".sdef"} {
			if data, err := os.ReadFile(filepath.Join(res, filepath.Base(f))); err == nil {
				return data, true
			}
		}
	}
	if out, err := exec.Command("sdef", path).Output(); err == nil && len(out) > 0 {
		return out, false
	}
	return nil, false
}

// installedBundle returns the name of the installed application whose
// bundle ID is id, or "".
func installedBundle(id string) string {
	installedMu.Lock()
	defer installedMu.Unlock()
	if name, ok := installedIDs[id]; ok {
		return name
	}
	name := ""
	if safeQuery(id) {
		if path := spotlight("kMDItemCFBundleIdentifier == '" + id + "'"); path != "" {
			name = strings.TrimSuffix(filepath.Base(path), ".app")
		}
	}
	installedIDs[id] = name
	return name
}

// findApp returns the path of the installed application name: in a folder
// of applications, or wherever Spotlight finds it.
func findApp(name string) string {
	home, _ := os.UserHomeDir()
	for _, dir := range []string{"/Applications", "/System/Applications", "/System/Applications/Utilities",
		filepath.Join(home, "Applications"), "/System/Library/CoreServices"} {
		p := filepath.Join(dir, name+".app")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if !safeQuery(name) {
		return ""
	}
	return spotlight("kMDItemContentType == 'com.apple.application-bundle' && (kMDItemFSName == '" + name + ".app' || kMDItemDisplayName == '" + name + "')")
}

// safeQuery reports whether s can go in a Spotlight query between quotes.
func safeQuery(s string) bool { return s != "" && !strings.ContainsAny(s, `'"\*`) }

// spotlight returns the first file that the Spotlight query q finds.
func spotlight(q string) string {
	out, err := exec.Command("mdfind", q).Output()
	if err != nil {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return first
}

// dictFromSdef builds a dictionary from an application's terms.
func dictFromSdef(ts []SdefTerm) *dict {
	set := termSet{
		dicts: map[string]*dict{}, bundleScopes: map[string]string{},
		unpiped: map[string]bool{}, typeNames: map[string]bool{},
		synonymTerms: map[string]string{}, synonymEvents: map[string]string{},
		systemApps: map[string]bool{},
	}
	for _, t := range ts {
		if t.Hidden && set.dicts["app"] != nil {
			// A hidden term never replaces a visible one, as in genterms.
			d := set.dicts["app"]
			code := normalizeCode(t.Code)
			if (t.Kind == "c" && d.classes[code] != "") || (t.Kind == "p" && d.props[code] != "") ||
				(t.Kind == "e" && d.enums[code] != "") || (t.Kind == "v" && d.events[code] != "") {
				continue
			}
		}
		set.addTerm([]string{"app", t.Kind, t.Code, t.Name, t.Plural})
	}
	if d := set.dicts["app"]; d != nil {
		return d
	}
	return newDict()
}
