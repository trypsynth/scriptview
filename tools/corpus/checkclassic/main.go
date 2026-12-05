// Command checkclassic checks the stacks and projects in a corpus folder
// against the parts of each file that repeat each other.
//
// Usage:
//
//	go run ./tools/corpus/checkclassic stacks FOLDER...
//	go run ./tools/corpus/checkclassic projects FOLDER...
//	go run ./tools/corpus/checkclassic notprojects FOLDER...
//
// For stacks, it compares the number of cards in each stack's header with
// the cards that scriptview finds, by format, and counts the stacks with
// private access and the scripts in AppleScript, which must all decompile
// with no placeholders left. For projects, it counts the projects, the
// standalones, and their scripts, by kind. notprojects checks that none of
// the files in the folders and the folders in them, from other corpora, passes for a project. With
// -v, it lists the stacks whose card counts don't match.
package main

import (
	"crypto/sha1"
	"encoding/binary"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/trypsynth/scriptview/internal/classic"
	"github.com/trypsynth/scriptview/internal/hypercard"
	"github.com/trypsynth/scriptview/internal/scpt"
	"github.com/trypsynth/scriptview/internal/supercard"
)

var hashName = regexp.MustCompile(`^[0-9a-f]{12}$`)

var verbose = flag.Bool("v", false, "list the stacks whose card counts don't match")

func main() {
	flag.Parse()
	if flag.NArg() < 2 {
		fmt.Fprintln(os.Stderr, "usage: checkclassic [-v] stacks|projects|notprojects FOLDER...")
		os.Exit(2)
	}
	// The collectors name files by their hash, so a file in two folders is
	// the same file: count it once.
	var files []string
	seen := map[string]bool{}
	for _, dir := range flag.Args()[1:] {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if hashName.MatchString(d.Name()) {
				if seen[d.Name()] {
					return nil
				}
				seen[d.Name()] = true
			}
			files = append(files, path)
			return nil
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	switch flag.Arg(0) {
	case "stacks":
		stacks(files)
	case "projects":
		projects(files)
	case "notprojects":
		notProjects(files)
	default:
		fmt.Fprintln(os.Stderr, "unknown check:", flag.Arg(0))
		os.Exit(2)
	}
}

// dataFork returns a file's data fork: the file, or its data fork if it's
// in MacBinary, AppleSingle, or BinHex.
func dataFork(b []byte) []byte {
	if f, ok := classic.Unwrap(b); ok {
		return f.Data
	}
	return b
}

// stackHeader returns the format version, the number of cards, and whether
// the stack has private access, from its STAK block.
func stackHeader(b []byte) (version, cards int, private bool, ok bool) {
	if len(b) >= 0x20 && string(b[:4]) == "HCSA" { // a PowerPC standalone
		off := int(binary.BigEndian.Uint32(b[16:]))
		if off < 0x20 || off > len(b) {
			return 0, 0, false, false
		}
		b = b[off:]
	}
	if len(b) < 80 || string(b[4:8]) != "STAK" {
		return 0, 0, false, false
	}
	var order binary.ByteOrder = binary.BigEndian
	if binary.LittleEndian.Uint32(b[16:]) == 5 { // HyperCard IIGS
		order = binary.LittleEndian
	}
	version = int(order.Uint32(b[16:]))
	cards = int(order.Uint32(b[44:]))
	private = order.Uint16(b[76:])&0x2000 != 0
	return version, cards, private, true
}

func format(version int) string {
	switch {
	case version == 5:
		return "HyperCard IIGS"
	case version == 8 || version == 9:
		return "HyperCard 1.x"
	case version == 10:
		return "HyperCard 2.x"
	}
	return "other"
}

// script is one script of a stack: its language, its compiled data for a
// script in AppleScript, and its text.
type script struct {
	language string
	compiled []byte
	text     string
}

func stacks(files []string) {
	type tally struct{ stacks, match, private, privateScripts int }
	byFormat := map[string]*tally{}
	var mismatched []string
	var asScripts, asFailed, notStacks, failed int
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// An IIGS stack can start like MacBinary, so try the file as it is
		// first.
		b := raw
		version, cards, private, ok := stackHeader(b)
		if !ok {
			b = dataFork(raw)
			version, cards, private, ok = stackHeader(b)
		}
		if !ok {
			notStacks++
			if *verbose {
				fmt.Println("  not a stack:", path)
			}
			continue
		}
		f := format(version)
		t := byFormat[f]
		if t == nil {
			t = &tally{}
			byFormat[f] = t
		}
		t.stacks++
		s, err := hypercard.Parse(b)
		if err != nil {
			failed++
			continue
		}
		scripts := []script{{s.Language, s.Compiled, s.Script}}
		for _, bg := range s.Backgrounds {
			scripts = append(scripts, script{bg.Language, bg.Compiled, bg.Script})
			for _, p := range bg.Parts {
				scripts = append(scripts, script{p.Language, p.Compiled, p.Script})
			}
		}
		for _, c := range s.Cards {
			scripts = append(scripts, script{c.Language, c.Compiled, c.Script})
			for _, p := range c.Parts {
				scripts = append(scripts, script{p.Language, p.Compiled, p.Script})
			}
		}
		hasScript := false
		for _, sc := range scripts {
			if sc.text != "" || len(sc.compiled) > 0 {
				hasScript = true
			}
			if sc.language != "AppleScript" || len(sc.compiled) == 0 {
				continue
			}
			asScripts++
			if !decompiles(sc.compiled) {
				asFailed++
			}
		}
		if private {
			t.private++
			if hasScript {
				t.privateScripts++
			}
			continue // the header's numbers are scrambled
		}
		if cards == len(s.Cards) {
			t.match++
		} else {
			mismatched = append(mismatched, fmt.Sprintf("%s: header %d, found %d", path, cards, len(s.Cards)))
		}
	}
	names := make([]string, 0, len(byFormat))
	for f := range byFormat {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		t := byFormat[f]
		fmt.Printf("%s: %d stacks; card counts match in %d of the %d without private access; %d with private access, %d of them with scripts\n",
			f, t.stacks, t.match, t.stacks-t.private, t.private, t.privateScripts)
	}
	fmt.Printf("%d files aren't stacks; %d stacks fail to read\n", notStacks, failed)
	fmt.Printf("AppleScript: %d scripts, %d fail to decompile or leave placeholders\n", asScripts, asFailed)
	if *verbose {
		for _, m := range mismatched {
			fmt.Println("  " + m)
		}
	}
}

// decompiles reports whether a compiled AppleScript decompiles, with no
// placeholders such as <lit13> or <ref-24> left in its source.
func decompiles(b []byte) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	f, err := scpt.Parse(b)
	if err != nil {
		return false
	}
	src := scpt.Decompile(f)
	return !strings.Contains(src, "<lit") && !strings.Contains(src, "<ref") && !strings.Contains(src, "damaged file")
}

func projects(files []string) {
	var count, standalones, failed, notProjects, scripts, tokenized, detokenized int
	versions := map[string]int{}
	// The same project can be in the corpus raw and in MacBinary, with its
	// resource fork: count each data fork once.
	seen := map[[sha1.Size]byte]bool{}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		b := dataFork(raw)
		if !supercard.IsProject(b) {
			notProjects++
			continue
		}
		sum := sha1.Sum(b)
		if seen[sum] {
			continue
		}
		seen[sum] = true
		p, err := supercard.Parse(b)
		if err != nil {
			failed++
			continue
		}
		count++
		if f, ok := classic.Unwrap(raw); ok && f.Type == "APPL" || len(b) > 4 && string(b[:4]) == "Joy!" {
			standalones++
		}
		versions[fmt.Sprintf("%d.%d", p.Major, p.Minor)]++
		out := p.Scripts()
		scripts += strings.Count(out, "\n-- ")
		tokenized += strings.Count(out, supercard.Tokenized)
		detokenized += strings.Count(out, supercard.Detokenized)
	}
	fmt.Printf("%d distinct projects, %d of them standalones in MacBinary; %d fail to read; %d files aren't projects\n", count, standalones, failed, notProjects)
	vs := make([]string, 0, len(versions))
	for v := range versions {
		vs = append(vs, v)
	}
	sort.Strings(vs)
	for _, v := range vs {
		fmt.Printf("  format %s: %d\n", v, versions[v])
	}
	fmt.Printf("about %d scripts; %d rebuilt from tokens, %d tokenized left unread\n", scripts, detokenized, tokenized)
}

func notProjects(files []string) {
	taken := 0
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if supercard.IsProject(dataFork(raw)) {
			taken++
			fmt.Println("  taken for a project:", path)
		}
	}
	fmt.Printf("%d files, %d taken for projects\n", len(files), taken)
}
