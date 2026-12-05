// gensctokens writes internal/supercard/tokens.tsv: the words of SuperTalk
// by the codes that SuperCard 2's tokenized scripts store, from the runtime
// in a SuperCard 2 standalone.
//
// The runtime's DATA 0 resource holds the words as Pascal strings, sorted,
// each padded to an even length, and a table of 6-byte entries: a code, 2
// bytes, then an A5-relative pointer, 4 bytes, to the end of the word's
// string. The distance from A5 to the start of DATA 0 isn't in the resource,
// so this takes the distance that puts the most pointers at the end of a
// word. Words that mean the same, such as card and cd, share a code.
//
// Run from the repo root with a 68k SuperCard 2 standalone in MacBinary:
//
//	go run ./tools/gensctokens standalone.bin > internal/supercard/tokens.tsv
package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/trypsynth/scriptview/internal/classic"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: gensctokens standalone.bin")
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	f, ok := classic.Unwrap(b)
	if !ok {
		log.Fatal("not MacBinary, AppleSingle, or BinHex")
	}
	d, ok := classic.Resources(f.Rsrc, "DATA")[0]
	if !ok {
		log.Fatal("no DATA 0 resource")
	}

	// The table: the longest run of entries whose pointer is negative and
	// within 64 KB of A5.
	start, n := 0, 0
	for i := 0; i+6 <= len(d); i++ {
		k := 0
		for i+6*(k+1) <= len(d) && d[i+6*k+2] == 0xFF && d[i+6*k+3] == 0xFF {
			k++
		}
		if k > n {
			start, n = i, k
		}
	}
	if n < 500 {
		log.Fatalf("no table of codes: the longest run has %d entries", n)
	}

	// ends maps the even offset after each word's string to the word.
	ends := map[int][]string{}
	for s := range d {
		l := int(d[s])
		if l == 0 || l > 40 || s+1+l > len(d) {
			continue
		}
		w := d[s+1 : s+1+l]
		if !printable(w) {
			continue
		}
		e := s + 1 + l
		e += e & 1
		ends[e] = append(ends[e], string(w))
	}
	type entry struct {
		code uint16
		ptr  int
	}
	var entries []entry
	for i := range n {
		e := d[start+6*i:]
		entries = append(entries, entry{binary.BigEndian.Uint16(e), int(int32(binary.BigEndian.Uint32(e[2:])))})
	}
	bestK, best := 0, 0
	for k := 0; k < 1<<16; k += 2 {
		hits := 0
		for _, e := range entries {
			if len(ends[k+e.ptr]) > 0 {
				hits++
			}
		}
		if hits > best {
			bestK, best = k, hits
		}
	}
	words := map[uint16][]string{}
	for _, e := range entries {
		ws := ends[bestK+e.ptr]
		// Codes below 1000 are names, literals, and punctuation, which
		// the scripts store in other ways.
		if len(ws) == 0 || e.code < 1000 || e.code == 0xFFFF {
			continue
		}
		// A shorter candidate is the tail of a longer word's string.
		w := slices.MaxFunc(ws, func(a, b string) int { return len(a) - len(b) })
		if !slices.Contains(words[e.code], w) {
			words[e.code] = append(words[e.code], w)
		}
	}
	codes := slices.Sorted(func(yield func(uint16) bool) {
		for c := range words {
			if !yield(c) {
				return
			}
		}
	})
	fmt.Printf("# SuperTalk's words by token code, from SuperCard 2's runtime: see tools/gensctokens.\n")
	for _, c := range codes {
		ws := words[c]
		slices.Sort(ws)
		fmt.Printf("%d\t%s\n", c, strings.Join(ws, " "))
	}
	log.Printf("%d entries, %d at a word with A5 at %d; %d codes", n, best, bestK, len(codes))
}

func printable(w []byte) bool {
	for _, c := range w {
		if c <= ' ' || c >= 0x7F {
			return false
		}
	}
	return true
}
