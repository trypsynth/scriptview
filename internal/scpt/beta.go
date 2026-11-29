package scpt

import (
	"encoding/binary"
	"strings"
)

// The AppleScript 1.0b1 beta (FASD 0.95) stores the same syntax tree as
// later versions with a different node alphabet: later versions inserted new
// node types, which shifted the letters after them. The beta also lays out a
// few nodes differently, stores no parentheses, and uses other kind bytes for
// terms and identifiers. translateBeta rewrites a beta object graph into the
// AppleScript 1.0 form, so the rest of the decompiler reads it unchanged.

// betaNodeKind maps a beta node letter to the AppleScript 1.0 letter.
func betaNodeKind(k byte) byte {
	switch {
	case k >= '4' && k <= 'E': // references, insertion points, comparisons
		return k - 3
	case k >= 'H' && k <= 'N': // starts with … not, commands
		return k - 5
	case k >= 'P' && k <= 'i': // lists … control statements, arithmetic, as
		return k - 6
	case k == 'j': // unary minus
		return 'd'
	case k == 'k': // get
		return 'e'
	case k >= 'm' && k <= 'z': // me … copy
		return k - 7
	}
	return k
}

// Beta term and identifier kinds.
const (
	betaKindEvent = 0x31 // suite(4) + event(4) + parameter information
	betaKindCode  = 0x32 // a property code
	betaKindIdent = 0x33
)

// betaFlags maps the flags of a beta node, already relettered, to the 1.0 bits.
func betaFlags(kind byte, f uint16, isStmt bool) uint16 {
	switch kind {
	case nodeLine:
		if isStmt {
			switch f {
			case 0, 3: // a -- comment after a statement, or on its own line
				return commentLine
			case 4:
				return commentBlock
			case 5:
				return commentNone // a blank line
			}
		}
		switch f {
		case 6:
			return flagContinuation // ¬ before the expression
		case 7:
			return flagContinuation | flagPossessive // ¬ after it
		case 8:
			return flagThe
		}
		return 0
	case nodeIndex: // index: first and last keep 0x1; 1st, 2nd use 0x2 later
		if f == 4 {
			return flagNumericOrdinal
		}
		return f
	case nodeOf: // of: in, my, its
		switch f {
		case 1:
			return flagThe
		case 3:
			return flagAltSyntax
		case 4:
			return flagPossessive
		}
		return 0
	case nodeEq, nodeNE: // is, is equal to; is not, isn't equal to
		switch {
		case f == 1 && kind == nodeEq:
			return flagIsForm
		case f == 1:
			return flagThe
		case f == 3:
			return flagAltSyntax
		}
		return 0
	case nodeLT: // comes before
		if f == 3 {
			return flagComesForm
		}
		return 0
	case nodeGT: // comes after
		if f == 3 {
			return flagComesForm
		}
		return 0
	case nodeStartsWith: // begins with
		if f == 1 {
			return flagThe
		}
		return 0
	case nodeContains: // is contained by
		if f == 1 {
			return flagAltSyntax
		}
		return 0
	case nodeCall: // a command written after its direct parameter: x exists
		if f == 1 || f == 5 {
			return flagIsForm
		}
		return 0
	case nodeHandler: // `to` instead of `on`
		if f == 1 {
			return flagThe
		}
		return 0
	case nodeBefore, nodeAfter, nodeBeginning: // in front of, in back of, behind; front
		if f != 0 {
			return flagThe
		}
		return 0
	case nodeIf, nodeWhose: // one-line if; where instead of whose
		return f
	}
	return 0
}

// emptyBodies lists, for each node kind, the children that hold a body.
var emptyBodies = map[byte][]int{
	nodeTell: {0}, nodeTry: {0, 3}, nodeRepeat: {0}, nodeRepeatTimes: {0}, nodeRepeatWhile: {0}, nodeRepeatUntil: {0}, nodeRepeatIn: {0}, nodeRepeatFrom: {0},
	nodeIf: {1, 3}, nodeScript: {1}, nodeHandler: {1},
}

// betaTranslator holds the objects of a beta file while its passes rewrite them.
type betaTranslator struct {
	objs   []*object
	byRef  map[nodeID]*object
	next   nodeID
	minRef nodeID
}

// translateBeta rewrites the objects of a beta file in place and returns the
// list with any objects it added.
func translateBeta(objs []*object) []*object {
	t := &betaTranslator{objs: objs}
	t.fixEarlyBuildSymbols()
	t.numberInlineObjects()
	stmtLine := t.findStatementLines()
	t.translateNodes(stmtLine)
	t.parenthesizeRangeEnds()
	return t.objs
}

// fixEarlyBuildSymbols handles scripts with a kind 18 root, the 8-item form.
// They come from an earlier build whose symbol table lacks the second index
// and ID entries: their true and false are entries 123 and 124, where later
// beta files keep those key forms.
func (t *betaTranslator) fixEarlyBuildSymbols() {
	objs := t.objs
	if len(objs) > 0 && objs[0].ref == 0 && objs[0].typ == objValueBlock2 && objs[0].kind == 18 {
		for _, o := range objs {
			if o.typ == objSymbol && len(o.data) == 4 {
				if v := binary.BigEndian.Uint32(o.data); v&7 == 1 && v>>3 >= 123 {
					o.data = binary.BigEndian.AppendUint32(nil, v+2<<3)
				}
			}
		}
	}
}

// newRef returns a fresh positive reference number.
func (t *betaTranslator) newRef() nodeID {
	if t.next < 0x7ffe {
		t.next++
	}
	return t.next
}

// numberInlineObjects gives every inline node and list a fresh positive
// number. The decompiler follows only shared (non-negative) references to
// them, as later compilers write them. Values stay inline.
func (t *betaTranslator) numberInlineObjects() {
	maxRef := nodeID(0)
	for _, o := range t.objs {
		if o.ref > maxRef {
			maxRef = o.ref
		}
	}
	renum := map[nodeID]nodeID{}
	t.next = maxRef
	t.minRef = nodeID(0)
	for _, o := range t.objs {
		if o.ref < t.minRef {
			t.minRef = o.ref
		}
	}
	for _, o := range t.objs {
		if o.ref < 0 && (isContainer(o.typ) || o.typ == objString) { // comments too
			if _, ok := renum[o.ref]; !ok {
				renum[o.ref] = t.newRef()
			}
		}
	}
	t.byRef = map[nodeID]*object{}
	for _, o := range t.objs {
		if r, ok := renum[o.ref]; ok {
			o.ref = r
		}
		for i, c := range o.refs {
			if r, ok := renum[c]; ok {
				o.refs[i] = r
			}
		}
		if _, ok := t.byRef[o.ref]; !ok {
			t.byRef[o.ref] = o
		}
	}
}

// add registers a new object and returns its reference.
func (t *betaTranslator) add(o *object) nodeID {
	if isContainer(o.typ) {
		o.ref = t.newRef()
	} else if t.minRef > -0x7ffe {
		t.minRef--
		o.ref = t.minRef // values stay inline, where the decompiler names them
	}
	t.objs = append(t.objs, o)
	t.byRef[o.ref] = o
	return o.ref
}

func (t *betaTranslator) isNil(ref nodeID) bool {
	o := t.byRef[ref]
	return o == nil || (o.typ == objSymbol && len(o.data) == 0) || (o.typ == objList && len(o.refs) == 0)
}

// varNode wraps a user identifier in a variable node.
func (t *betaTranslator) varNode(ref nodeID) nodeID {
	if o := t.byRef[ref]; o != nil && o.typ == objUserID {
		return t.add(&object{typ: objCmdBlock, kind: nodeVar, refs: []nodeID{ref}})
	}
	return ref
}

// findStatementLines finds the statements. They are the items of blocks, the
// bodies of compound statements and the comment lines; everything else under
// an 's' is an expression.
func (t *betaTranslator) findStatementLines() map[nodeID]bool {
	stmtLine := map[nodeID]bool{}
	for _, o := range t.objs {
		if o.typ == objCmdBlock && o.kind == 's' && (o.flags <= 5 || t.isNil(child0refs(o.refs))) {
			stmtLine[o.ref] = true
		}
	}
	return stmtLine
}

// translateNodes relabels every node and code object and rewrites the nodes
// whose layout differs from the 1.0 form.
func (t *betaTranslator) translateNodes(stmtLine map[nodeID]bool) {
	for _, o := range t.objs {
		switch o.typ {
		case objCodeID:
			translateBetaCode(o)
			continue
		case objUserID:
			if o.kind == betaKindIdent {
				o.kind = identTypeMarker
			}
			continue
		case objCmdBlock:
		default:
			continue
		}
		o.kind = betaNodeKind(o.kind)
		o.flags = betaFlags(o.kind, o.flags, stmtLine[o.ref])
		t.clearEmptyBodies(o)
		switch o.kind {
		case nodeLiteral:
			t.expandReference(o)
		case nodeCall:
			t.moveCallArguments(o)
		case nodeHandler:
			t.translateHandler(o)
		case nodeTry:
			t.translateTry(o)
		case nodeScript:
			t.translateScriptName(o)
		}
	}
}

// translateBetaCode relabels a code object from its beta kind.
func translateBetaCode(o *object) {
	switch o.kind {
	case osKindConstant:
		if len(o.data) == 4 { // an enumerator without its type
			o.data = append([]byte("enum"), o.data...)
		}
	case betaKindEvent:
		o.kind = osKindEvent
	case betaKindCode:
		o.kind = osKindCode2
	}
}

// clearEmptyBodies replaces the bodies stored as a literal nil with no child.
func (t *betaTranslator) clearEmptyBodies(o *object) {
	for _, i := range emptyBodies[o.kind] {
		if i < len(o.refs) {
			if c := t.byRef[o.refs[i]]; c != nil && c.typ == objCmdBlock && betaNodeKind(c.kind) == nodeLiteral && t.isNil(child0refs(c.refs)) {
				o.refs[i] = 0
			}
		}
	}
}

// expandReference expands a precompiled reference into reference nodes.
func (t *betaTranslator) expandReference(o *object) {
	if len(o.refs) == 1 {
		if kind, refs, ok := specNode(o.refs[0], t.byRef, t.add, 0); ok {
			o.kind, o.refs = kind, refs
		}
	}
}

// moveCallArguments moves the positional arguments of a handler call to the labeled slot.
func (t *betaTranslator) moveCallArguments(o *object) {
	if len(o.refs) == 3 && t.isNil(o.refs[1]) {
		if c := t.byRef[o.refs[2]]; c != nil && c.typ == objList && len(c.refs) > 0 {
			o.refs[1], o.refs[2] = o.refs[2], 0
		}
	}
}

// translateHandler rewrites a handler from [name, body, direct parameter, positional parameters].
func (t *betaTranslator) translateHandler(o *object) {
	if len(o.refs) < 2 {
		return
	}
	args := nodeID(0)
	if len(o.refs) > 2 && !t.isNil(o.refs[2]) {
		args = t.varNode(o.refs[2])
	} else if len(o.refs) > 3 && !t.isNil(o.refs[3]) {
		args = o.refs[3]
	}
	sig := t.add(&object{typ: objCmdBlock, kind: nodeCall, refs: []nodeID{o.refs[0], args, 0}})
	o.refs = []nodeID{sig, o.refs[1]}
}

// translateTry rewrites a try from [body, error variable, error parameters, handler].
func (t *betaTranslator) translateTry(o *object) {
	if len(o.refs) < 4 {
		return
	}
	msg, params, handler := o.refs[1], o.refs[2], o.refs[3]
	if t.isNil(msg) {
		msg = 0
	} else {
		msg = t.varNode(msg)
	}
	if t.isNil(params) {
		params = 0
	}
	if h := t.byRef[handler]; h == nil || h.typ != objCmdBlock || (betaNodeKind(h.kind) == nodeLiteral && t.isNil(child0refs(h.refs))) {
		handler = 0 // an empty `on error` clause stores a nil literal
	}
	clause := t.add(&object{typ: objCmdBlock, kind: nodeError, refs: []nodeID{0, msg, params}})
	o.refs = []nodeID{o.refs[0], clause, handler}
}

// translateScriptName turns the name of a script object from a string into an identifier.
func (t *betaTranslator) translateScriptName(o *object) {
	if len(o.refs) > 0 {
		if s := t.byRef[o.refs[0]]; s != nil && s.typ == objString && len(s.data) >= 2 {
			if n := int(binary.BigEndian.Uint16(s.data)); 2+n <= len(s.data) {
				name := s.data[2 : 2+n]
				lower := []byte(strings.ToLower(string(name)))
				data := binary.BigEndian.AppendUint16(nil, uint16(len(lower)))
				data = append(data, lower...)
				if string(lower) == string(name) {
					data = append(data, 0, 0)
				} else {
					data = binary.BigEndian.AppendUint16(data, uint16(len(name)))
					data = append(data, name...)
				}
				o.refs[0] = t.add(&object{typ: objUserID, kind: identTypeMarker, data: data})
			}
		}
	}
}

// parenthesizeRangeEnds adds the parentheses a reference needs as one end of a
// range, which beta files don't store: text from (end of word 1) to (end of word 2).
func (t *betaTranslator) parenthesizeRangeEnds() {
	for _, o := range t.objs {
		if o.typ != objCmdBlock || o.kind != nodeRange || len(o.refs) != 3 {
			continue
		}
		for i := 1; i < 3; i++ {
			c := t.byRef[o.refs[i]]
			if c == nil || c.typ != objCmdBlock {
				continue
			}
			if c.kind == nodeLine && c.flags&flagParens == 0 {
				if in := t.byRef[child0refs(c.refs)]; in != nil && in.typ == objCmdBlock && in.kind == nodeOf {
					c.flags |= flagParens
				}
			} else if c.kind == nodeOf {
				o.refs[i] = t.add(&object{typ: objCmdBlock, kind: nodeLine, flags: flagParens, refs: []nodeID{o.refs[i], 0}})
			}
		}
	}
}

func child0refs(refs []nodeID) nodeID {
	if len(refs) == 0 {
		return 0
	}
	return refs[0]
}

// isContainer reports whether objects of type typ hold references to others.
func isContainer(typ byte) bool {
	switch typ {
	case objCmdBlock, objList, objBinding, objPointerBlock, objValueBlock, objValueBlock2:
		return true
	}
	return false
}

// specNode expands a precompiled reference, a typed vector of kind 21 to 31
// whose first item is the container, into the node kind and children of an
// equivalent reference. Values inside it get literal nodes.
func specNode(ref nodeID, byRef map[nodeID]*object, add func(*object) nodeID, depth int) (byte, []nodeID, bool) {
	v := byRef[ref]
	if v == nil || (v.typ != objValueBlock && v.typ != objValueBlock2) || len(v.refs) == 0 || depth > 32 {
		return 0, nil, false
	}
	lit := func(r nodeID) nodeID {
		if w := byRef[r]; w != nil && w.typ == objCmdBlock {
			return r
		}
		if k, refs, ok := specNode(r, byRef, add, depth+1); ok {
			return add(&object{typ: objCmdBlock, kind: k, refs: refs})
		}
		return add(&object{typ: objCmdBlock, kind: nodeLiteral, refs: []nodeID{r}})
	}
	it := v.refs[1:]
	var part nodeID
	switch {
	case v.kind == 21 && len(it) == 1: // property
		part = add(&object{typ: objCmdBlock, kind: nodeProp, refs: []nodeID{it[0]}})
	case v.kind == 22 && len(it) == 1, v.kind == 23 && len(it) == 1: // every, some
		part = add(&object{typ: objCmdBlock, kind: nodeEvery + byte(v.kind-22), refs: []nodeID{it[0]}})
	case v.kind == 24 && len(it) == 2: // index
		part = add(&object{typ: objCmdBlock, kind: nodeIndex, refs: []nodeID{it[0], lit(it[1])}})
	case v.kind == 27 && len(it) == 3: // range
		part = add(&object{typ: objCmdBlock, kind: nodeRange, refs: []nodeID{it[0], lit(it[1]), lit(it[2])}})
	case v.kind == 28 && len(it) == 1, v.kind == 29 && len(it) == 1: // before, after
		part = add(&object{typ: objCmdBlock, kind: nodeBefore + byte(v.kind-28), refs: []nodeID{it[0]}})
	case v.kind == 30 && len(it) == 0, v.kind == 31 && len(it) == 0: // beginning, end
		part = add(&object{typ: objCmdBlock, kind: nodeBeginning + byte(v.kind-30)})
	default:
		return 0, nil, false
	}
	c := byRef[v.refs[0]]
	if c == nil || (c.typ == objSymbol && len(c.data) == 0) {
		p := byRef[part]
		return p.kind, p.refs, true
	}
	return nodeOf, []nodeID{part, lit(v.refs[0])}, true
}
