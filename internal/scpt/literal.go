package scpt

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/trypsynth/scriptview/internal/mactext"
)

// formatReal prints a real the way AppleScript does: always with a decimal
// point, switching to exponent notation for very large or small magnitudes.
func formatReal(v float64) string {
	if a := math.Abs(v); a != 0 && (a >= 1e4 || a <= 1e-3) {
		m := strings.ToUpper(strconv.FormatFloat(v, 'E', -1, 64))
		mant, exp, _ := strings.Cut(m, "E")
		if !strings.Contains(mant, ".") {
			mant += ".0"
		}
		if exp[0] == '+' {
			exp = "+" + strings.TrimLeft(exp[1:], "0")
		} else {
			exp = "-" + strings.TrimLeft(exp[1:], "0")
		}
		return mant + "E" + exp
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// formatRealRounded prints a real as Script Editor does: like formatReal,
// but rounded to 12 decimal places outside exponent notation (3.14159265359).
func formatRealRounded(v float64) string {
	if a := math.Abs(v); a != 0 && (a >= 1e4 || a <= 1e-3) {
		return formatReal(v)
	}
	s := strings.TrimRight(strconv.FormatFloat(v, 'f', 12, 64), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

// displayAppName renders an application alias's file name the way Script
// Editor does on the version of macOS imitated: by name for applications that
// it finds, and as the bare file name ("Foo.app") for ones it cannot find.
// The best mode names every application.
func (dc *decompState) displayAppName(file string) string {
	if i := strings.LastIndex(file, "/"); i >= 0 && macOS != 0 && !strings.Contains(file, ":") && !dc.slashSeen[file] {
		// A classic file name can have a slash, which macOS takes for the
		// end of a folder's name: osadecompile prints MW C/C++ 68K as C++
		// 68K the first time, and in full after that. (A file name can't
		// have a colon, which a remote application's URL has.)
		if dc.slashSeen == nil {
			dc.slashSeen = map[string]bool{}
		}
		dc.slashSeen[file] = true
		file = file[i+1:]
	}
	name := strings.TrimSuffix(file, ".app")
	if renamed, ok := renamedApp(name); ok {
		return renamed // macOS resolves the old name to the renamed app
	}
	if appPresent(name) {
		return name
	}
	// An application it can't find by name, such as one with a localized
	// name, "Editor de scripts", or an old one, SimpleText: macOS finds the
	// application with the creator code in the alias, if it has one.
	if code := dc.appCreator[file]; code != "" {
		if app := bundleScope(code); app != "" && appPresent(app) {
			return app
		}
	}
	// An application it can't find, by the name of its file, which macOS
	// prints decomposed, as file names are.
	return decompose(file)
}

// macEpoch is the zero point of classic Mac OS LongDateTime values.
var macEpoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)

// descLiteral renders an AEDesc literal: dates as `date "…"`, anything else
// as raw «data TYPE0123…».
func descLiteral(d descRec) string {
	if d.typ == "ldt " && len(d.data) == 8 {
		secs := int64(binary.BigEndian.Uint64(d.data))
		t := time.Unix(macEpoch.Unix()+secs, 0).UTC() // no Duration overflow for far dates
		return "date " + quoteAS(t.Format("Monday, January 2, 2006 at 3:04:05"+dateSpace()+"PM"))
	}
	if d.typ == "alis" {
		if path, ok := aliasPath(d.data); ok {
			return "alias " + quoteAS(path)
		}
	}
	return fmt.Sprintf("«data %s%X»", d.typ, d.data)
}

// aliasPath renders an alias record as the HFS path Script Editor shows: its
// volume-relative POSIX path (extended tag 18) on the startup volume, or
// failing that the recorded full HFS path (tag 2). Folders end with ':'.
func aliasPath(rec []byte) (string, bool) {
	// userType(4) size(2) version(2) kind(2) … then tagged extended data at 150.
	if len(rec) < 150 {
		return "", false
	}
	a := rec
	folder := binary.BigEndian.Uint16(a[8:]) == 1
	hfs, _ := aliasTag(a, aliasTagHFSPath)
	posix, _ := aliasTag(a, aliasTagPOSIXPath)
	path := mactext.MacRoman(hfs)
	if len(posix) > 0 {
		path = "Macintosh HD:" + strings.ReplaceAll(strings.TrimPrefix(string(posix), "/"), "/", ":")
	}
	if path == "" {
		return "", false
	}
	if folder && !strings.HasSuffix(path, ":") {
		path += ":"
	}
	return path, true
}

// Tags of an alias record's extended data.
const (
	aliasTagHFSPath     = 2
	aliasTagUnicodeName = 14
	aliasTagPOSIXPath   = 18 // relative to the volume's mount point
	aliasTagMountPoint  = 19
)

// aliasTag returns one tagged item of an alias record's extended data, which
// starts at offset 150.
func aliasTag(rec []byte, tag nodeID) ([]byte, bool) {
	for p := 150; p+4 <= len(rec); {
		t := nodeID(int16(binary.BigEndian.Uint16(rec[p:])))
		n := int(binary.BigEndian.Uint16(rec[p+2:]))
		if t == -1 || p+4+n > len(rec) {
			break
		}
		if t == tag {
			return rec[p+4 : p+4+n], true
		}
		p += 4 + n + n%2
	}
	return nil, false
}

// quoteAS renders s as an AppleScript string literal. Only backslash and
// double quote are escaped; tabs and newlines stay literal, as Script Editor
// prints them. A CR is a line break too, so CR LF is two, as Script Editor
// shows it; but scriptview's own output writes the CR of a CR LF as \r,
// which compiles back to the same text.
func quoteAS(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	if macOS == 0 {
		s = strings.ReplaceAll(s, "\r\n", `\r`+"\n")
	}
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, contMarkByte, "") // cannot occur in real text
	return `"` + s + `"`
}

// decomposed holds the canonical decompositions of the letters with accents
// in Mac Roman, and of ≠: the form that macOS gives the names of files.
var decomposed = map[rune]string{
	'Ä': "A\u0308",
	'Å': "A\u030a",
	'Ç': "C\u0327",
	'É': "E\u0301",
	'Ñ': "N\u0303",
	'Ö': "O\u0308",
	'Ü': "U\u0308",
	'á': "a\u0301",
	'à': "a\u0300",
	'â': "a\u0302",
	'ä': "a\u0308",
	'ã': "a\u0303",
	'å': "a\u030a",
	'ç': "c\u0327",
	'é': "e\u0301",
	'è': "e\u0300",
	'ê': "e\u0302",
	'ë': "e\u0308",
	'í': "i\u0301",
	'ì': "i\u0300",
	'î': "i\u0302",
	'ï': "i\u0308",
	'ñ': "n\u0303",
	'ó': "o\u0301",
	'ò': "o\u0300",
	'ô': "o\u0302",
	'ö': "o\u0308",
	'õ': "o\u0303",
	'ú': "u\u0301",
	'ù': "u\u0300",
	'û': "u\u0302",
	'ü': "u\u0308",
	'≠': "=\u0338",
	'À': "A\u0300",
	'Ã': "A\u0303",
	'Õ': "O\u0303",
	'ÿ': "y\u0308",
	'Ÿ': "Y\u0308",
	'Â': "A\u0302",
	'Ê': "E\u0302",
	'Á': "A\u0301",
	'Ë': "E\u0308",
	'È': "E\u0300",
	'Í': "I\u0301",
	'Î': "I\u0302",
	'Ï': "I\u0308",
	'Ì': "I\u0300",
	'Ó': "O\u0301",
	'Ô': "O\u0302",
	'Ò': "O\u0300",
	'Ú': "U\u0301",
	'Û': "U\u0302",
	'Ù': "U\u0300",
}

// decompose returns s in the decomposed form that file names take on macOS,
// for the characters of Mac Roman: É becomes E and a combining acute accent.
func decompose(s string) string {
	var b strings.Builder
	for _, r := range s {
		if d, ok := decomposed[r]; ok {
			b.WriteString(d)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
