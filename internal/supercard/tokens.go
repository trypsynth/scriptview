package supercard

import (
	"bytes"
	_ "embed"
	"slices"
	"strconv"
	"strings"
)

// SuperCard 2's Standalone Maker can store a standalone's scripts
// tokenized, without their text. A tokenized script starts with the
// marker 13 45 77 FF. Either the marker comes again 40 bytes in, after a
// header, or the pool follows it at once. The pool is a length, 4 bytes,
// then the script's names, strings, and numbers, run together. Then come
// the tokens, 12 bytes each: a code, 2 bytes, the token's offset and
// length, 2 bytes each, FFFF, and 4 zero bytes. The last token has code 1.
//
// Code 0 ends a line, 2 is a string, 3 a number, and 4 a name: for these
// three, the offset is into the pool. 5 and 6 are parentheses. Codes from
// 1000 on are SuperTalk's words and operators, and the offset is the
// token's place in the script's text, which the comments took up too: the
// tokens leave them out.

//go:embed tokens.tsv
var tokensTSV string

// tokenWords holds SuperTalk's words by code, from SuperCard 2's runtime.
// Words that mean the same, such as card and cd, share a code: a token's
// length tells which one the script had.
var tokenWords = func() map[uint16][]string {
	m := map[uint16][]string{}
	for line := range strings.Lines(tokensTSV) {
		code, words, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || strings.HasPrefix(code, "#") {
			continue
		}
		c, err := strconv.Atoi(code)
		if err != nil {
			continue
		}
		m[uint16(c)] = strings.Fields(words)
	}
	return m
}()

// tokenSymbols are the operators that aren't words, by code and length.
// The runtime's table of words doesn't have them: they come from where
// they stand in scripts. = shares its code with is, and ≠ with <>.
var tokenSymbols = map[uint16]map[int]string{
	5:    {1: "("},
	6:    {1: ")"},
	1001: {1: "+"},
	1003: {1: "^"},
	1004: {1: "*"},
	1005: {1: "/"},
	1008: {1: "-"},
	1009: {1: "&"},
	1010: {2: "&&"},
	1011: {1: "<"},
	1012: {1: ">"},
	1013: {1: "≤", 2: "<="},
	1014: {1: "≥", 2: ">="},
	1018: {1: "="},
	1019: {1: "≠", 2: "<>"},
	5024: {1: ","}, // the constant comma's code
}

// token is one token of a tokenized script.
type token struct {
	code   uint16
	off, n int
	text   string
	placed bool // off is the token's place in the script
	open   bool // a "(" : no space after it
	close  bool // a ")" or ",": no space before it
}

// detokenize rebuilds a tokenized script's text, one line for each line
// of the script. It reports false if r isn't a tokenized script.
func (ps *parser) detokenize(r []byte) (string, bool) {
	if !bytes.HasPrefix(r, tokenized) {
		return "", false
	}
	p := 4
	if len(r) >= 44 && bytes.Equal(r[40:44], tokenized) {
		p = 44
	}
	if p+4 > len(r) {
		return "", false
	}
	n := int(be.Uint32(r[p:]))
	if n > len(r)-p-4 {
		return "", false
	}
	pool := r[p+4 : p+4+n]
	p += 4 + n
	var lines [][]token
	var line []token
	for {
		if p+12 > len(r) {
			return "", false
		}
		code, off, n := be.Uint16(r[p:]), int(be.Uint16(r[p+2:])), int(be.Uint16(r[p+4:]))
		p += 12
		switch code {
		case 0:
			lines = append(lines, line)
			line = nil
			continue
		case 1:
			if len(line) > 0 {
				lines = append(lines, line)
			}
			return ps.joinLines(lines), true
		}
		t := token{code: code, off: off, n: n, placed: true}
		switch {
		case code >= 2 && code <= 4:
			if off+n > len(pool) {
				return "", false
			}
			t.text, t.placed = ps.text(pool[off:off+n]), false
		default:
			t.text = tokenText(code, n)
		}
		t.open = t.text == "("
		t.close = t.text == ")" || t.text == ","
		line = append(line, t)
	}
}

// tokenText is the text of a token with a code from the table: the word or
// operator of its length.
func tokenText(code uint16, n int) string {
	if s, ok := tokenSymbols[code][n]; ok {
		return s
	}
	words := tokenWords[code]
	if len(words) == 0 {
		return "«token " + strconv.Itoa(int(code)) + "»"
	}
	var fit []string
	for _, w := range words {
		if len(w) == n {
			fit = append(fit, w)
		}
	}
	switch {
	case len(fit) == 0:
		return words[0]
	case slices.Contains(fit, "of"):
		// in and of share a code and a length. Where one of them
		// would do, of always does.
		return "of"
	}
	return fit[0]
}

// joinLines lays out the tokens of each line. Between two tokens whose
// places are known, there is a space if there was one in the script.
// Names, strings, and numbers have no place: where the space before the
// next token that has one leaves room for a space around each of them,
// they get one, and otherwise they go next to parentheses and commas.
func (ps *parser) joinLines(lines [][]token) string {
	out := make([]string, len(lines))
	for i, line := range lines {
		var b strings.Builder
		for j, t := range line {
			if j > 0 && space(line, j) {
				b.WriteByte(' ')
			}
			b.WriteString(t.text)
		}
		out[i] = b.String()
	}
	return strings.Join(out, "\n")
}

// space reports whether a space goes before line[j].
func space(line []token, j int) bool {
	prev, t := line[j-1], line[j]
	if prev.placed && t.placed {
		return t.off > prev.off+prev.n
	}
	// The run of unplaced tokens that t or prev is in, and the placed
	// tokens around it.
	lo := j - 1
	if !t.placed {
		lo = j
	}
	for lo > 0 && !line[lo-1].placed {
		lo--
	}
	hi := lo
	for hi < len(line) && !line[hi].placed {
		hi++
	}
	if lo > 0 && hi < len(line) {
		a, z := line[lo-1], line[hi]
		width := 0
		for _, u := range line[lo:hi] {
			width += u.n
		}
		switch room := z.off - (a.off + a.n) - width; room {
		case 0:
			return false
		case hi - lo + 1:
			return true
		}
	}
	return !prev.open && !t.close
}
