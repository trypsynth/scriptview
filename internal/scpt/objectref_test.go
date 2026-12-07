package scpt

import "testing"

// TestObjectRef prints the precompiled object references that recorded
// scripts store as the objects of their commands, as osadecompile does.
func TestObjectRef(t *testing.T) {
	dc := newBuilder().dc
	dc.scopes = []string{"Finder"}
	dc.appByID[1] = "Finder.app"
	code := func(id nodeID, c string) { dc.osCode[id] = c }
	wrap := func(id nodeID, typ byte, refs ...nodeID) {
		dc.wraps[id] = refs
		dc.wrapType[id] = typ
	}
	code(-1, "sdsk")
	code(-2, "cfol")
	code(-3, "file")
	code(-4, "trsh")
	code(-5, "cwin")
	dc.comments[10] = "Docs"
	dc.comments[11] = "Read Me"

	// file "Read Me" of folder "Docs" of startup disk
	wrap(20, wrapSpecifier, 1, -1)
	wrap(21, wrapNamed, 20, -2, 10)
	wrap(22, wrapNamed, 21, -3, 11)
	wrap(23, wrapObject, 22)
	// trash
	wrap(30, wrapSpecifier, 1, -4)
	wrap(31, wrapObject, 30)
	// every window
	wrap(40, wrapEvery, 1, -5)
	wrap(41, wrapObject, 40)
	// {folder "Docs", trash}
	wrap(50, wrapNamed, 1, -2, 10)
	wrap(51, wrapObject, 50)
	wrap(52, wrapItems, 51, 31)
	dc.intByRef[-6] = 2
	wrap(53, wrapList, -6, 52)

	for _, c := range []struct {
		ref  nodeID
		want string
	}{
		{23, `file "Read Me" of folder "Docs" of startup disk`},
		{31, "trash"},
		{41, "every window"},
		{53, `{folder "Docs", trash}`},
	} {
		if got := dc.litRef(c.ref); got != c.want {
			t.Errorf("ref %d: got %q, want %q", c.ref, got, c.want)
		}
	}
}

// TestBareReturn prints a return whose value is an empty slot, as
// AppleScript 1.1 stores a return without a value, as a bare return.
func TestBareReturn(t *testing.T) {
	dc := newBuilder().dc
	dc.refName[-1] = ""
	dc.nodes[2] = nodeRec{typ: nodeLiteral, children: []nodeID{-1}}
	ret := nodeRec{typ: nodeReturn, children: []nodeID{2}}
	if got := dc.returnStmt(ret, 0); len(got) != 1 || got[0] != "return" {
		t.Errorf("got %q, want return", got)
	}
}

// TestDecompose decomposes the accented letters of Mac Roman, as macOS
// decomposes the names of files.
func TestDecompose(t *testing.T) {
	if got, want := decompose("Éditeur ≠ Ñ"), "Éditeur ≠ Ñ"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestPluralOf prints every with the singular where the terminology has no
// plural: a class of AppleScript's own without one, and a property.
func TestPluralOf(t *testing.T) {
	dc := newBuilder().dc
	dc.osCode[-1] = "csel"
	dc.osCode[-2] = "cwor"
	for code, name := range dc.dictSet()["AppleScript"].classes {
		if name == "styled text" {
			dc.osCode[-3] = code
		}
	}
	for ref, want := range map[nodeID]string{-1: "every selection-object", -2: "words", -3: "styled text"} {
		if got := dc.pluralOf(ref); got != want {
			t.Errorf("%s: got %q, want %q", dc.osCode[ref], got, want)
		}
	}
}

// TestOldOf prints `of` for the 'n' nodes, flags 0x304, that old compilers
// wrote with the bit that otherwise means `in`.
func TestOldOf(t *testing.T) {
	dc := newBuilder().dc
	dc.refName[-1], dc.refName[-2] = "a", "b"
	dc.nodes[1] = nodeRec{typ: nodeVar, children: []nodeID{-1}}
	dc.nodes[2] = nodeRec{typ: nodeVar, children: []nodeID{-2}}
	for flags, want := range map[uint16]string{0: "a of b", flagThe: "a in b", 0x304: "a of b"} {
		dc.nodes[3] = nodeRec{typ: nodeOf, flags: flags, children: []nodeID{1, 2}}
		if got := dc.expr(3); got != want {
			t.Errorf("flags %#x: got %q, want %q", flags, got, want)
		}
	}
}

// An application that macOS doesn't have by name is found by the creator
// code in its alias, as a localized Script Editor or SimpleText is.
func TestAppByCreator(t *testing.T) {
	dc := &decompState{appCreator: map[string]string{"Editor de scripts": "ToyS", "Unknown App": "zzzz"}}
	for name, want := range map[string]string{
		"Editor de scripts": "Script Editor",
		"Unknown App":       "Unknown App",
		"Finder":            "Finder",
	} {
		if got := dc.displayAppName(name); got != want {
			t.Errorf("displayAppName(%q) = %q, want %q", name, got, want)
		}
	}
	// macOS takes a slash for the end of a folder's name, the first time.
	for _, want := range []string{"C++ 68K 1.2", "MW C/C++ 68K 1.2"} {
		if got := dc.displayAppName("MW C/C++ 68K 1.2"); got != want {
			t.Errorf("displayAppName(MW C/C++ 68K 1.2) = %q, want %q", got, want)
		}
	}
}

// A break after a record key's colon has no space before ¬, and after a
// property's ` : ` it does, as osadecompile prints them.
func TestWithBreak(t *testing.T) {
	for in, want := range map[string]string{
		"{name:":             "{name:¬",
		"property equates :": "property equates : ¬",
		"set x to":           "set x to ¬",
		"{":                  "{¬",
	} {
		if got := withBreak(in); got != want {
			t.Errorf("withBreak(%q) = %q, want %q", in, got, want)
		}
	}
}

// Old compilers set flags 0x300 on every range, and osadecompile prints them
// with thru when they start with a number, and with from otherwise.
func TestOldRange(t *testing.T) {
	dc := newBuilder().dc
	dc.refName[-1], dc.refName[-2] = "i", "n"
	dc.intByRef[-3] = 1
	dc.osCode[-4] = "cha "
	dc.nodes[1] = nodeRec{typ: nodeVar, children: []nodeID{-1}}
	dc.nodes[2] = nodeRec{typ: nodeVar, children: []nodeID{-2}}
	dc.nodes[3] = nodeRec{typ: nodeLiteral, children: []nodeID{-3}}
	for _, tc := range []struct {
		from nodeID
		want string
	}{{1, "characters from i to n"}, {3, "characters 1 thru n"}} {
		// 0x300 and 0x600 both, and the alternate syntax bit, which
		// old compilers set too, still prints thru.
		for _, flags := range []uint16{flagThe | flagOldOf, 0x400 | flagOldOf | flagParens, flagThe | flagOldOf | flagAltSyntax} {
			got := dc.rangeExpr(nodeRec{typ: nodeRange, flags: flags, children: []nodeID{-4, tc.from, 2}})
			if got != tc.want {
				t.Errorf("flags %#x: got %q, want %q", flags, got, tc.want)
			}
		}
	}
}

// Old compilers set the possessive bit on of references too (flags
// 0x306), which osadecompile prints with of.
func TestOldPossessive(t *testing.T) {
	b := newBuilder()
	b.node(1, nodeRec{typ: nodeOf, flags: 0x306})
	b.node(2, nodeRec{typ: nodeOf, flags: flagPossessive})
	if b.dc.nodes[1].flags&flagPossessive != 0 || b.dc.nodes[2].flags&flagPossessive == 0 {
		t.Errorf("flags %#x, %#x", b.dc.nodes[1].flags, b.dc.nodes[2].flags)
	}
}

// A label that the command's dictionary doesn't give keeps its code under
// --macos, as osadecompile prints it; the best mode names the core suite's
// labels, and a label the command has under another code.
func TestParamFallback(t *testing.T) {
	defer SetMacOS(26) // TestMain's version
	dc := newBuilder().dc
	dc.osCode[-1], dc.osCode[-2] = "prdt", "usin"
	for v, want := range map[int][2]string{26: {"«class prdt»", "«class usin»"}, 0: {"with properties", "«class usin»"}} {
		if v == 0 {
			SetBest()
		} else if err := SetMacOS(v); err != nil {
			t.Fatal(err)
		}
		for i, ref := range []nodeID{-1, -2} {
			if got := dc.paramLabel("aevtodoc", ref); got != want[i] {
				t.Errorf("macOS %d: got %q, want %q", v, got, want[i])
			}
		}
		dc.osCode[-3] = "prmp" // classic choose file name's with prompt, now prmt
		want := map[int]string{26: "«class prmp»", 0: "with prompt"}[v]
		if got := dc.paramLabel("sysonwfl", -3); got != want {
			t.Errorf("macOS %d: got %q, want %q", v, got, want)
		}
	}
}

// AppleScript 1.x's `command returning x` is a set with the alternate
// syntax flag, which osadecompile prints as written.
func TestReturning(t *testing.T) {
	dc := newBuilder().dc
	dc.refName[-1], dc.refName[-2] = "a", "b"
	dc.nodes[1] = nodeRec{typ: nodeVar, children: []nodeID{-1}}
	dc.nodes[2] = nodeRec{typ: nodeVar, children: []nodeID{-2}}
	for flags, want := range map[uint16]string{0: "set b to a", flagAltSyntax: "a returning b"} {
		if got := dc.setStmt(nodeRec{typ: nodeSet, flags: flags, children: []nodeID{1, 2}}, 0); len(got) != 1 || got[0] != want {
			t.Errorf("flags %d: got %q, want %q", flags, got, want)
		}
	}
}

// Like osadecompile, --macos names a plain code only by a class or property;
// the best mode also takes a constant's name, as path to's.
func TestKindOrderConstants(t *testing.T) {
	defer SetMacOS(26) // TestMain's version
	for v, want := range map[int]int{26: 2, 0: 3} {
		if v == 0 {
			SetBest()
		} else if err := SetMacOS(v); err != nil {
			t.Fatal(err)
		}
		if got := len(kindOrder(kindValue)); got != want {
			t.Errorf("macOS %d: %d namespaces, want %d", v, got, want)
		}
		if got := len(kindOrder(kindClass)); got != want {
			t.Errorf("macOS %d: %d class namespaces, want %d", v, got, want)
		}
	}
}
