package scpt

import (
	"fmt"
	"strings"
)

// objectAlias builds a reference from MakeObjectAlias's operands.
func (bh *bcHandler) objectAlias(in instr, stack *[]stackVal) (nodeID, error) {
	b := bh.b
	pop := func() (stackVal, error) {
		s := *stack
		if len(s) == 0 {
			return stackVal{}, errUnsupported{in, "stack underflow"}
		}
		v := s[len(s)-1]
		*stack = s[:len(s)-1]
		return v, nil
	}
	kind := in.args[0]
	switch kind {
	case 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11:
	default:
		return 0, errUnsupported{in, fmt.Sprintf("alias kind %d", kind)}
	}
	if kind == 5 { // container whose test
		test, err := pop()
		if err != nil {
			return 0, err
		}
		container, err := pop()
		if err != nil {
			return 0, err
		}
		id := b.node(nodeWhose, container.id, test.id)
		if t := b.out.nodes[test.id]; len(t.children) > 0 && b.out.nodes[t.children[0]].typ == nodeIt {
			b.out.nodes[id] = nodeRec{typ: nodeWhose, flags: flagAltSyntax, children: []nodeID{container.id, test.id}} // where it > 1
		}
		return id, nil
	}
	var idx, idx2, form stackVal
	var err error
	if kind == 4 { // [container, class, value, key form]
		if form, err = pop(); err != nil {
			return 0, err
		}
	}
	switch kind {
	case 3, 4:
		if idx, err = pop(); err != nil {
			return 0, err
		}
	case 6:
		if idx2, err = pop(); err != nil {
			return 0, err
		}
		if idx, err = pop(); err != nil {
			return 0, err
		}
	}
	var cls stackVal
	if kind != 9 && kind != 10 { // beginning and end have no class; middle item does
		if cls, err = pop(); err != nil {
			return 0, err
		}
	}
	container, err := pop()
	if err != nil {
		return 0, err
	}
	if container.gotten {
		if cn := b.out.nodes[container.id]; isReference(cn) {
			container.id = b.node(nodeGet, container.id) // item 1 of (get selection), (get x whose …), name of (get item 1)
		}
	}
	var part nodeID
	switch kind {
	case 0: // property
		part = cls.id
	case 1: // every class
		part = b.node(nodeEvery, bh.keyOf(cls.id))
		if b.out.osCode[bh.keyOf(cls.id)] == "prop" {
			// properties of x is every «class prop» of x; "every property"
			// doesn't parse.
			b.out.nodes[part] = nodeRec{typ: nodeEvery, flags: flagAltSyntax, children: []nodeID{bh.keyOf(cls.id)}}
		}
	case 2: // some class
		part = b.node(nodeSome, bh.keyOf(cls.id))
	case 3: // class index
		if b.out.osCode[bh.keyOf(cls.id)] == "capp" && b.out.nodes[idx.id].typ == nodeLiteral && b.out.nodes[container.id].typ == nodeIt {
			// application "X" is a constant; built at run time, its name
			// was an expression: application (get "X"). Of a machine, it's
			// always built at run time.
			idx.id = b.node(nodeGet, idx.id)
		}
		part = b.node(nodeIndex, bh.keyOf(cls.id), idx.id)
	case 4: // class named/id value
		code := "name"
		if f := b.out.nodes[form.id]; len(f.children) > 0 && b.out.osCode[f.children[0]] != "" {
			code = b.out.osCode[f.children[0]]
		}
		part = b.node(nodeKey, bh.keyOf(cls.id), idx.id, b.termRef(fasCode{kind: osKindCode, code: code}))
	case 6: // class from thru to
		// An end that is an element of the range's own container leaves
		// the container out: x's text 1 thru text item -2.
		for _, end := range []*stackVal{&idx, &idx2} {
			if en := b.out.nodes[end.id]; en.typ == nodeOf && len(en.children) == 2 && en.children[1] == container.id {
				end.id = en.children[0]
			}
		}
		n := b.node(nodeRange, bh.keyOf(cls.id), idx.id, idx2.id)
		b.out.nodes[n] = nodeRec{typ: nodeRange, flags: flagThe, children: []nodeID{bh.keyOf(cls.id), idx.id, idx2.id}}
		part = n
	case 7, 8: // [class] before/after container
		part = b.node(map[int]byte{7: nodeBefore, 8: nodeAfter}[kind], bh.keyOf(cls.id))
	case 9:
		part = b.node(nodeBeginning)
	case 10:
		part = b.node(nodeEnd)
	case 11:
		part = b.node(nodeMiddle, bh.keyOf(cls.id))
	}
	if container.it {
		if next, ok := bh.index[in.off+in.size]; ok && !container.tested && next < len(bh.prog) && bh.prog[next].name == "GCSwap" {
			return b.node(nodeOf, part, container.id), nil // {name, visible} of it: one it for the list
		}
		if p := b.out.nodes[part]; kind == 0 && (p.typ == nodeVar || p.typ == nodeProp) {
			// A plain name alone would be a variable (its option_down), and
			// a class name alone the class (its file); the renderer decides.
			flags := uint16(flagPossessive)
			if p.typ == nodeProp {
				flags |= flagImplicitIts
			}
			id := b.node(nodeOf, part, b.node(nodeIt))
			b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flags, children: []nodeID{part, b.out.nodes[id].children[1]}}
			if flags&flagImplicitIts != 0 && len(bh.h.vars) > 0 {
				// set its location to x, in a handler with a variable
				// location: without its, the variable. A variable named
				// by a term is kept by its code.
				vars := map[string]bool{}
				for i, v := range bh.h.vars {
					if c, ok := bh.h.varTerms[i]; ok {
						vars["#"+c.code] = true
					} else if v != "" {
						vars[strings.ToLower(v)] = true
					}
				}
				if b.out.itsVars == nil {
					b.out.itsVars = map[nodeID]map[string]bool{}
				}
				b.out.itsVars[id] = vars
			}
			return id, nil
		}
		return part, nil // implicit container: the tell target or whose's it
	}
	if cn := b.out.nodes[container.id]; (kind == 3 || kind == 4) && cn.typ == nodeMe && b.out.osCode[bh.keyOf(cls.id)] == "psxf" && (bh.tellDepth == 0 || b.out.nodes[idx.id].typ == nodeLiteral) {
		// POSIX file "/x", not … of me; but application (name) of me. In a
		// tell block, POSIX file x takes the tell target, so a me container
		// was written out: my POSIX file x.
		return part, nil
	}
	if kind == 4 && b.out.nodes[container.id].typ == nodeMe && b.out.osCode[bh.keyOf(cls.id)] == "capp" {
		return part, nil // application id "x" is always of me
	}
	if cn := b.out.nodes[container.id]; kind == 3 && cn.typ == nodeMe && b.out.osCode[bh.keyOf(cls.id)] == "psxf" {
		id := b.node(nodeOf, part, container.id)
		b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagAltSyntax, children: []nodeID{part, container.id}} // my POSIX file x
		return id, nil
	}
	id := b.node(nodeOf, part, container.id)
	if kind == 0 {
		b.out.propertyRefs[id] = true
	}
	if cn := b.out.nodes[container.id]; kind == 0 && cn.typ == nodeMe && b.out.nodes[part].typ == nodeVar {
		b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagAltSyntax, children: []nodeID{part, container.id}} // my counter
		return id, nil
	}
	if (kind == 0 || kind == 3) && bh.isObjCTarget(container.id) {
		// current application's NSString, x's |length|, current
		// application's class "NSEvent": the ASObjC idiom.
		b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagPossessive, children: []nodeID{part, container.id}}
	}
	return id, nil
}

// popArgs pops a count and that many values.
func popArgs(in instr, stack *[]stackVal) ([]stackVal, error) {
	s := *stack
	if len(s) == 0 {
		return nil, errUnsupported{in, "missing argument count"}
	}
	n := s[len(s)-1]
	if n.count < 0 || n.count > len(s)-1 {
		return nil, errUnsupported{in, "bad argument count"}
	}
	args := append([]stackVal(nil), s[len(s)-1-n.count:len(s)-1]...)
	*stack = s[:len(s)-1-n.count]
	return args, nil
}

// positionalCall builds handler(args…) from PositionalMessageSend.
func (bh *bcHandler) positionalCall(in instr, stack *[]stackVal) (nodeID, error) {
	b := bh.b
	args, err := popArgs(in, stack)
	if err != nil {
		return 0, err
	}
	s := *stack
	if len(s) == 0 {
		return 0, errUnsupported{in, "missing call target"}
	}
	target := s[len(s)-1]
	*stack = s[:len(s)-1]
	ids := make([]nodeID, len(args))
	for i, a := range args {
		ids[i] = b.stmtValue(a) // an evaluated reference is an explicit get: f(get x of y)
	}
	call := b.node(nodeCall, b.keyRef(bh.lit(in.args[0])), b.cons(ids), b.ref())
	if target.it {
		return call, nil
	}
	n := nodeRec{typ: nodeOf, children: []nodeID{call, b.stmtValue(target)}, flags: flagPossessive}
	if b.out.nodes[target.id].typ == nodeMe {
		n.flags = flagAltSyntax // my call()
	}
	id := b.node(nodeOf)
	b.out.nodes[id] = n
	return id, nil
}

// messageSend builds a command or labeled handler call from MessageSend:
// [target/direct, key, value, …, count].
func (bh *bcHandler) messageSend(in instr, stack *[]stackVal) (nodeID, error) {
	b := bh.b
	args, err := popArgs(in, stack)
	if err != nil {
		return 0, err
	}
	if len(args)%2 != 0 {
		return 0, errUnsupported{in, "odd parameter list"}
	}
	s := *stack
	if len(s) == 0 {
		return 0, errUnsupported{in, "missing direct parameter"}
	}
	direct := s[len(s)-1]
	*stack = s[:len(s)-1]
	var keys, values []nodeID
	for i := 0; i < len(args); i += 2 {
		key := bh.keyOf(args[i].id)
		if b.out.osCode[key] == "Krtn" {
			// set {year:y} to current date asks the command for just
			// those keys; the source doesn't write it.
			continue
		}
		keys = append(keys, key)
		values = append(values, b.stmtValue(args[i+1])) // a GetData here is an explicit get
	}
	name := bh.lit(in.args[0])
	directID := b.ref()
	if !direct.it {
		directID = b.stmtValue(direct) // log (get class of x)
	}
	labels := b.ref()
	if len(keys) > 0 {
		labels = b.cells(keys, values)
	}
	if bh.myDepth != 0 && bh.myDepth == len(*stack)+1 && !direct.it && !(b.out.nodes[direct.id].typ == nodeMe && noDirectCommand(name)) {
		// my (display dialog "a"): me pushed and dropped before the
		// command's own parameters.
		bh.myDepth = 0
		call := b.node(nodeLine, b.node(nodeCall, b.keyRef(name), directID, labels))
		b.out.nodes[call] = nodeRec{typ: nodeLine, flags: flagParens, children: b.out.nodes[call].children}
		me := b.node(nodeMe)
		id := b.node(nodeOf, call, me)
		b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagAltSyntax, children: []nodeID{call, me}}
		return id, nil
	}
	if b.out.nodes[direct.id].typ == nodeMe && (bh.tellDepth > 0 && len(keys) > 0 && b.definesHandler(name) || noDirectCommand(name) && (bh.tellDepth > 0 || !bh.inContinue)) {
		// In a tell, a command goes to the target unless written with my:
		// my (offset of x in y).
		call := b.node(nodeLine, b.node(nodeCall, b.keyRef(name), b.ref(), labels))
		b.out.nodes[call] = nodeRec{typ: nodeLine, flags: flagParens, children: b.out.nodes[call].children}
		id := b.node(nodeOf, call, direct.id)
		b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagAltSyntax, children: []nodeID{call, direct.id}}
		return id, nil
	}
	return b.node(nodeCall, b.keyRef(name), directID, labels), nil
}

// noDirectCommand reports whether name is a Standard Additions command with
// no direct parameter, so me sent to one in a tell is its target: my (current date).
func noDirectCommand(name fasValue) bool {
	c, ok := name.(fasCode)
	return ok && terms.dicts[""].noDirect[c.code]
}

// definesHandler reports whether name is a handler of the script: an
// identifier, or a command such as offset that the script redefines (path
// to me stays a command with me as its direct parameter).
func (b *bcBuilder) definesHandler(name fasValue) bool {
	c, ok := name.(fasCode)
	if !ok {
		return true
	}
	for _, h := range b.src.allHandlers() {
		if hc, ok := h.name.(fasCode); ok && hc.code == c.code {
			return true
		}
	}
	return false
}

// errorCommand builds `error msg number n …` from Error:
// [me, key, value, …, count, message].
func (bh *bcHandler) errorCommand(in instr, stack *[]stackVal) (nodeID, error) {
	b := bh.b
	s := *stack
	if len(s) == 0 {
		return 0, errUnsupported{in, "missing error message"}
	}
	msg := s[len(s)-1]
	*stack = s[:len(s)-1]
	args, err := popArgs(in, stack)
	if err != nil {
		return 0, err
	}
	s = *stack
	if len(s) > 0 {
		*stack = s[:len(s)-1] // the PushMe target
	}
	var keys, values []nodeID
	for i := 0; i+1 < len(args); i += 2 {
		keys = append(keys, bh.keyOf(args[i].id))
		values = append(values, args[i+1].id)
	}
	labels := b.ref()
	if len(keys) > 0 {
		labels = b.cells(keys, values)
	}
	msgID := b.ref()
	if !msg.undefined {
		msgID = msg.id
	}
	return b.node(nodeError, b.ref(), msgID, labels), nil
}

// isCurrentApp reports whether id is the constant current application.
func (bh *bcHandler) isCurrentApp(id nodeID) bool {
	n := bh.b.out.nodes[id]
	return n.typ == nodeLiteral && bh.b.out.osCode[child0(n)] == "cura"
}

// isObjCTarget reports whether id is `current application` or a reference
// through it, where Script Editor output uses possessive ('s) syntax.
func (bh *bcHandler) isObjCTarget(id nodeID) bool {
	b := bh.b
	for range 16 {
		n, ok := b.out.nodes[id]
		if !ok {
			return false
		}
		switch n.typ {
		case nodeLiteral, nodeProp:
			return b.out.osCode[child0(n)] == "cura"
		case nodeOf:
			id = child(n, 1)
		default:
			return false
		}
	}
	return false
}
