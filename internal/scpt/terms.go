package scpt

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/trypsynth/scriptview/internal/mactext"
)

// coreDict holds AppleScript's own value classes, which take precedence over
// any application's spelling of the same code.
var coreDict = func() *dict {
	d := newDict()
	for _, code := range []string{"TEXT", "utxt", "list", "reco", "long", "doub", "nmbr", "bool", "ldt ", "alis", "enum", "scpt", "hand"} {
		d.classes[code] = fourCCNames[code]
	}
	return d
}()

// builtinDict holds the curated AppleScript language terminology below.
var builtinDict = &dict{
	classes: fourCCNames, props: fourCCNames, enums: func() map[string]string {
		m := maps.Clone(fourCCNames)
		maps.Copy(m, folderNames)
		return m
	}(),
	events: eventNames, params: map[string]string{}, plurals: map[string]string{},
	qenums: map[string]string{},
}

// folderNames holds the folders of Standard Additions' path to, which are
// constants: osadecompile names them only where a constant goes.
var folderNames = map[string]string{
	"desk": "desktop",
	"docs": "documents folder",
	"cusr": "home folder",
	"temp": "temporary items",
	"dlib": "library folder",
	"asup": "application support",
	"apps": "applications folder",
	"down": "downloads folder",
}

// fourCCNames maps four-char type/class/property/constant codes to the
// terminology AppleScript prints for them. Codes missing from this table are
// rendered with raw «class xxxx» syntax, which AppleScript itself accepts.
var fourCCNames = map[string]string{
	// Constants
	"true": "true",
	"fals": "false",
	"msng": "missing value",
	"null": "null",
	"yes ": "yes",
	"no  ": "no",
	"ask ": "ask",
	"pi  ": "pi",
	"tab ": "tab",
	"lnfd": "linefeed",
	"ret ": "return",
	"spac": "space",
	"quot": "quote",
	"me  ": "me",
	"rslt": "result",
	"ascr": "AppleScript",
	"cura": "current application",
	"firs": "first",
	"last": "last",
	"midd": "middle",
	"any ": "some",

	// Value classes
	"cobj": "item",
	"citm": "text item",
	"cha ": "character",
	"cwor": "word",
	"cpar": "paragraph",
	"ctxt": "text",
	"TEXT": "string",
	"utxt": "Unicode text",
	"list": "list",
	"reco": "record",
	"long": "integer",
	"doub": "real",
	"nmbr": "number",
	"bool": "boolean",
	"ldt ": "date",
	"alis": "alias",
	"file": "file",
	"enum": "constant",
	"scpt": "script",
	"hand": "handler",

	// Properties
	"pnam": "name",
	"pcls": "class",
	"ID  ": "id",
	"pidx": "index",
	"pcnt": "contents",
	"pALL": "properties",
	"prun": "running",
	"pare": "parent",
	"kMsg": "key",
	"shdt": "short date string",
	"scnd": "seconds",
	"from": "from",
	"osax": "scripting addition",
	"frmk": "framework",
	"rmte": "application responses",
	"obj ": "reference",
	"prop": "property",
	"cRGB": "RGB color",
	"jan ": "January",
	"feb ": "February",
	"mar ": "March",
	"apr ": "April",
	"may ": "May",
	"jun ": "June",
	"jul ": "July",
	"aug ": "August",
	"sep ": "September",
	"oct ": "October",
	"nov ": "November",
	"dec ": "December",
	"mon ": "Monday",
	"tue ": "Tuesday",
	"wed ": "Wednesday",
	"thu ": "Thursday",
	"fri ": "Friday",
	"sat ": "Saturday",
	"sun ": "Sunday",
	"vers": "version",
	"leng": "length",
	"rest": "rest",
	"rvse": "reverse",
	"txdl": "text item delimiters",
	"strq": "quoted form",
	"psxp": "POSIX path",
	"year": "year",
	"mnth": "month",
	"day ": "day",
	"wkdy": "weekday",
	"hour": "hours",
	"min ": "minutes",
	"days": "days",
	"week": "weeks",
	"time": "time",
	"tstr": "time string",
	"dstr": "date string",

	// Considering/ignoring attributes
	"case": "case",
	"whit": "white space",
	"hyph": "hyphens",
	"punc": "punctuation",
	"diac": "diacriticals",
	"expa": "expansion",
	"nume": "numeric strings",

	// Standard Additions results and folders
	"bhit": "button returned",
	"ttxt": "text returned",
	"gavu": "gave up",
}

// eventNames maps suite+event codes (8 chars) to command names.
var eventNames = map[string]string{
	// Standard Additions
	"sysodlog": "display dialog",
	"sysodisA": "display alert",
	"sysonotf": "display notification",
	"sysoexec": "do shell script",
	"sysottos": "say",
	"sysobeep": "beep",
	"sysodela": "delay",
	"sysorand": "random number",
	"sysoGMT ": "time to GMT",
	"sysooffs": "offset",
	"sysontoc": "ASCII character",
	"sysocton": "ASCII number",
	"sysostdf": "choose file",
	"sysostfl": "choose folder",
	"sysonfo4": "info for",
	"sysoload": "load script",
	"sysostor": "store script",
	"sysodsct": "run script",
	"gtqpchlt": "choose from list",
	"earsffdr": "path to",
	"JonsgClp": "the clipboard",
	"JonspClp": "set the clipboard to",
	"rdwrread": "read",
	"rdwrwrit": "write",
	"rdwropen": "open for access",
	"rdwrclos": "close access",
	"rdwrgeof": "get eof",
	"GURLGURL": "open location",
	"misccurd": "current date",
	"ascrcmnt": "log",
	"ascrerr ": "error",
	"ascrnoop": "launch",
	"miscidle": "idle",

	// Core / required suites
	"aevtoapp": "run",
	"aevtodoc": "open",
	"aevtpdoc": "print",
	"aevtquit": "quit",
	"aevtrapp": "reopen",
	"miscactv": "activate",
	"miscslct": "select",
	"corecnte": "count",
	"coreclos": "close",
	"coredelo": "delete",
	"coreclon": "duplicate",
	"coredoex": "exists",
	"corecrel": "make",
	"coremove": "move",
	"coresave": "save",
}

// paramNames maps labeled-parameter keywords (as used in command calls) to
// their terminology. These codes overlap with property codes, so they are
// looked up only in parameter position.
var paramNames = map[string]string{
	// display dialog / alert / notification
	"btns": "buttons",
	"dflt": "default button",
	"cbtn": "cancel button",
	"appr": "with title",
	"disp": "with icon",
	"givu": "giving up after",
	"dtxt": "default answer",
	"htxt": "hidden answer",
	"mesS": "message",
	"as A": "as",
	"subt": "subtitle",
	"nsou": "sound name",
	// say
	"wfsp": "waiting until completion",
	"VOIC": "using",
	"stng": "saving to",
	// do shell script
	"badm": "administrator privileges",
	"RApw": "password",
	"alen": "altering line endings",
	// error
	"errn": "number",
	"ptlr": "partial result",
	"erob": "from",
	"errt": "to",
	// path to
	"from": "from",
	"rtyp": "as",
	"fldc": "folder creation",
	// choose from list / file
	"prmp": "with prompt",
	"inSL": "default items",
	"okbt": "OK button name",
	"mlsl": "multiple selections allowed",
	"empL": "empty selection allowed",
	"ofty": "of type",
	// read / write
	"for ": "for",
	"befo": "before",
	"usin": "until",
	"refn": "to",
	"wrat": "starting at",
	"perm": "with write permission",
	// core suite
	"insh": "at",
	"prdt": "with properties",
	"data": "with data",
	"each": "each",
}

// coreParams holds the core suite's parameter labels, which name the
// same thing on any command: with properties, with data, at, each.
var coreParams = map[string]bool{"insh": true, "prdt": true, "data": true, "each": true}

// osTypeKind is the kind byte that follows an objCodeID record header.
const (
	osKindCode     = 0x0a // 4-byte class/property/constant code
	osKindCode2    = 0x2f // the same, in some AppleScript 1.0 files
	osKindConstant = 0x0b // type(4) + value(4), e.g. boov/true
	osKindEvent    = 0x2e // suite(4) + event(4) + result type(4) + flags…
)

// scanOSTypeNames scans raw FASD bytecode for objCodeID records:
//
//	0x0a ref(2, negative) len(2) kind(1) data(len)
//
// It returns the raw four-char code behind each term ref and the 8-char
// suite+event code behind each command ref. Names are resolved at render
// time, when the enclosing tell target (and so the dictionary) is known.
func scanOSTypeNames(body []byte) (osCode map[nodeID]string, evCode map[nodeID]string) {
	osCode = make(map[nodeID]string)
	evCode = make(map[nodeID]string)

	for i := 0; i+6 <= len(body); i++ {
		if body[i] != objCodeID {
			continue
		}
		ref := nodeID(int16(uint16(body[i+1])<<8 | uint16(body[i+2])))
		n := int(uint16(body[i+3])<<8 | uint16(body[i+4]))
		kind := body[i+5]
		if ref >= 0 || i+6+n > len(body) {
			continue
		}
		data := body[i+6 : i+6+n]
		var m map[nodeID]string
		var code string
		switch {
		case kind == osKindCode && n == 4 && isFourCC(data):
			m, code = osCode, string(data)
		case kind == osKindConstant && n == 8 && isFourCC(data[4:]):
			m, code = osCode, string(data[4:])
		case kind == osKindEvent && n >= 8 && isFourCC(data[:8]):
			m, code = evCode, string(data[:8])
		default:
			continue
		}
		if _, seen := m[ref]; !seen {
			m[ref] = code
		}
	}
	return osCode, evCode
}

//go:embed terms.tsv
var termsTSV string

// dict is one scripting dictionary's terminology, keyed by code.
type dict struct {
	classes, props, enums, events, params, plurals map[string]string
	// qenums holds enumerators keyed by "enumeration/enumerator" code.
	qenums map[string]string
	// words caches the set of lowercase term names, for spotting user
	// identifiers that must be written |piped|.
	words map[string]bool
	// labels caches each event's parameter labels (lowercase).
	labels map[string]map[string]bool
	// noDirect holds the commands that take no direct parameter.
	noDirect map[string]bool
}

// eventLabels returns the lowercase parameter labels of event in d.
func (d *dict) eventLabels(event string) map[string]bool {
	if d == nil {
		return nil
	}
	if d.labels == nil {
		d.labels = map[string]map[string]bool{}
		for key, name := range d.params {
			ev, _, _ := strings.Cut(key, "/")
			if d.labels[ev] == nil {
				d.labels[ev] = map[string]bool{}
			}
			d.labels[ev][strings.ToLower(name)] = true
		}
	}
	return d.labels[event]
}

// hasWord reports whether name (lowercase) is a term in d.
func (d *dict) hasWord(name string) bool {
	if d == nil {
		return false
	}
	if d.words == nil {
		d.words = map[string]bool{}
		for _, m := range []map[string]string{d.classes, d.props, d.enums, d.events, d.plurals, d.qenums} {
			for _, v := range m {
				d.words[strings.ToLower(v)] = true
			}
		}
	}
	return d.words[name]
}

func newDict() *dict {
	return &dict{
		classes: map[string]string{}, props: map[string]string{}, enums: map[string]string{},
		events: map[string]string{}, params: map[string]string{}, plurals: map[string]string{},
		qenums: map[string]string{}, noDirect: map[string]bool{},
	}
}

// termSet holds the terminology loaded from one TSV file.
type termSet struct {
	// dicts maps scope ("" = always in scope, else application name) to its
	// terminology.
	dicts map[string]*dict
	// bundleScopes maps (lowercase) bundle IDs to their scope.
	bundleScopes map[string]string
	// unpiped are AppleScript terms that Script Editor nonetheless leaves
	// unpiped as identifiers: those only defined in the aeut's legacy suites.
	unpiped map[string]bool
	// typeNames are unpiped words from AppleScript's Type Names suite, which
	// Standard Additions switches on: they are terms while it is loaded.
	typeNames map[string]bool
	// synonymTerms and synonymEvents hold legacy codes that dictionaries list
	// as <synonym code="…"/>; they name a code only when nothing else does.
	synonymTerms, synonymEvents map[string]string
	// systemApps holds (lowercase) names of applications that ship with macOS.
	systemApps map[string]bool
}

// terms is the current terminology, from the generated terms.tsv: the terms
// of the version of macOS imitated, or all of them, the newest name of each.
var terms = loadDicts(termsTSV, 0)

//go:embed classic.tsv
var classicTSV string

// classicDicts is dicts with the terms of classic Mac OS dictionaries added
// (tools/genclassic), for scripts from classic Mac OS. A classic term only
// names a code that the current dictionaries leave raw.
var classicDicts = func() map[string]*dict {
	out := make(map[string]*dict, len(terms.dicts))
	maps.Copy(out, terms.dicts)
	for scope, c := range loadDicts(classicTSV, 0).dicts {
		base := out[scope]
		merged := newDict()
		for _, pair := range [][2]map[string]string{
			{merged.classes, c.classes}, {merged.props, c.props}, {merged.enums, c.enums},
			{merged.events, c.events}, {merged.params, c.params}, {merged.plurals, c.plurals},
			{merged.qenums, c.qenums},
		} {
			maps.Copy(pair[0], pair[1])
		}
		if scope == "" {
			// Some scripting additions capitalized standard terms, such as
			// Window. Where a current dictionary spells the term in lowercase,
			// use that spelling instead.
			for _, pair := range [][2]map[string]string{{merged.classes, nil}, {merged.props, nil}} {
				for code, name := range pair[0] {
					if lower := strings.ToLower(name); lower != name && modernSpells(code, lower) {
						pair[0][code] = lower
					}
				}
			}
		}
		if base != nil {
			for _, pair := range [][2]map[string]string{
				{merged.classes, base.classes}, {merged.props, base.props}, {merged.enums, base.enums},
				{merged.events, base.events}, {merged.params, base.params}, {merged.plurals, base.plurals},
				{merged.qenums, base.qenums},
			} {
				// the current name wins
				maps.Copy(pair[0], pair[1])
			}
		}
		out[scope] = merged
	}
	return out
}()

// dictSet returns the dictionaries for this script: the classic set for
// scripts from classic Mac OS.
func (dc *decompState) dictSet() map[string]*dict {
	if dc.classic {
		return classicDicts
	}
	return terms.dicts
}

// webServiceScope holds the terminology of SOAP and XML-RPC servers, which
// applications named by an http:// URL use.
const webServiceScope = "http://"

// loadDicts reads a TSV file of terms. A line that lists versions of macOS
// is read only for those versions, or for v 0, which reads every line.
func loadDicts(tsv string, v int) termSet {
	t := termSet{
		dicts: map[string]*dict{}, bundleScopes: map[string]string{},
		unpiped: map[string]bool{}, typeNames: map[string]bool{},
		synonymTerms: map[string]string{}, synonymEvents: map[string]string{},
		systemApps: map[string]bool{},
	}
	for line := range strings.SplitSeq(tsv, "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		f := strings.Split(line, "\t")
		if v != 0 && len(f) > 5 && f[5] != "" && !hasVersion(f[5], v) {
			continue
		}
		t.addTerm(f)
	}
	return t
}

// hasVersion reports whether the comma-separated list of versions has v.
func hasVersion(list string, v int) bool {
	for s := range strings.SplitSeq(list, ",") {
		if n, err := strconv.Atoi(s); err == nil && n == v {
			return true
		}
	}
	return false
}

// addTerm adds one line of terms.tsv, split at its tabs, to t.
func (t *termSet) addTerm(f []string) {
	if len(f) < 4 {
		return
	}
	d := t.dicts[f[0]]
	if d == nil {
		d = newDict()
		t.dicts[f[0]] = d
	}
	code, name := normalizeCode(f[2]), f[3]
	switch f[1] {
	case "c":
		d.classes[code] = name
		if len(f) > 4 && f[4] != "" {
			d.plurals[code] = f[4]
		}
	case "p":
		d.props[code] = name
	case "e":
		d.enums[code] = name
	case "v":
		d.events[code] = name
	case "d":
		d.noDirect[code] = true
	case "a":
		d.params[code] = name
	case "E":
		d.qenums[code] = name
	case "b":
		t.bundleScopes[strings.ToLower(code)] = f[0]
	case "n":
		t.systemApps[strings.ToLower(code)] = true
	case "x":
		t.unpiped[code] = true
	case "y":
		t.unpiped[code] = true
		t.typeNames[code] = true
	case "sc", "sp":
		t.synonymTerms[code] = name
	case "sv":
		t.synonymEvents[code] = name
	}
}

// termKind selects which namespaces a lookup searches, in order.
type termKind int

const (
	kindValue    termKind = iota // property, then class, then constant
	kindClass                    // class, then property, then constant
	kindProperty                 // property, then class: never a constant
)

// lookup finds code in d, searching namespaces in the order kind implies.
func (d *dict) lookup(code string, kind termKind) string {
	if d == nil {
		return ""
	}
	order := []map[string]string{d.props, d.classes, d.enums}
	switch kind {
	case kindClass:
		order = []map[string]string{d.classes, d.props, d.enums}
	case kindProperty:
		order = order[:2]
	}
	for _, m := range order {
		if name, ok := m[code]; ok {
			return name
		}
	}
	return ""
}

// rawCode spells a code inside «class …» the way Script Editor does: its four
// bytes as Mac Roman, even when they are not printable.
func rawCode(code string) string {
	if hex, ok := strings.CutPrefix(code, "0x"); ok && len(hex) == 8 {
		if v, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return mactext.MacRoman(binary.BigEndian.AppendUint32(nil, uint32(v)))
		}
	}
	return code
}

// fourCC renders a four-byte code as text: Mac Roman when printable, else
// the 0xXXXXXXXX form that sdef files use for binary codes.
func fourCC(b []byte) string {
	if isFourCC(b) {
		return mactext.MacRoman(b)
	}
	return fmt.Sprintf("0x%08x", binary.BigEndian.Uint32(b))
}

// normalizeCode spells each four-byte part of a dictionary code the way
// fourCC spells codes read from scripts, so codes with control bytes (such
// as "ks$\x00", return key) match.
func normalizeCode(code string) string {
	parts := strings.Split(code, "/")
	for i, p := range parts {
		if b, ok := mactext.EncodeMacRoman(p); ok && len(b) == 4 {
			parts[i] = fourCC(b)
		}
	}
	return strings.Join(parts, "/")
}

// isFourCC reports whether b is made of printable Mac Roman or ASCII bytes.
func isFourCC(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

// modernSpells reports whether a current dictionary names class or property
// code with name.
func modernSpells(code, name string) bool {
	for _, d := range terms.dicts {
		if d.classes[code] == name || d.props[code] == name {
			return true
		}
	}
	return false
}
