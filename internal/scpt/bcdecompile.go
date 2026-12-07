package scpt

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Bytecode decompilation: rebuild a syntax tree from each handler's
// instructions by simulating the VM's operand stack, then render it with the
// same code that renders compiled syntax trees. This is the only way to read
// run-only scripts, which carry no syntax tree.
//
// The rebuilt tree lives in a fresh decompState whose node and term tables
// are synthesized here; flags are left zero, so the output uses AppleScript's
// default spellings.

// bcBuilder synthesizes nodes and term references.
type bcBuilder struct {
	// useTargets maps a use statement's target (as fasString prints it) to
	// its node, so `use name : …` can pick up its name.
	useTargets map[string]nodeID
	src        *decompState // the parsed file (for literal values)
	out        *decompState // the synthetic tree being built
	nextID     nodeID
	nextRef    nodeID
	// scopes holds the name tables of the script objects enclosing the
	// code being decompiled, outermost first.
	scopes [][]string
	// declared holds the globals that handlers use, which a handler's own
	// variable of the same name must have been declared local to hide.
	declared map[string]bool
	// propGlobals holds the top-level properties that a handler also
	// declares global: the handler reaches them as globals, and the others
	// as properties.
	propGlobals map[string]bool
	// prior holds the properties written so far, which the handlers after
	// them see.
	prior map[string]bool
	// emittedScripts names the script objects and handlers already written,
	// so another property holding the same one refers to it by name.
	emittedScripts map[*fasBlock]fasValue
	// hidesAdditions is set when a script object's use statements leave
	// out the scripting additions.
	hidesAdditions bool
}

func newBCBuilder(src *decompState) *bcBuilder {
	out := &decompState{
		nodes:      map[nodeID]nodeRec{},
		refName:    map[nodeID]string{},
		intByRef:   map[nodeID]int{},
		textByID:   map[nodeID]string{},
		paramMap:   map[nodeID][]nodeID{},
		wraps:      map[nodeID][]nodeID{},
		wrapType:   map[nodeID]byte{},
		appByID:    map[nodeID]string{},
		appCreator: src.appCreator,
		evCode:     map[nodeID]string{},
		realByID:   map[nodeID]float64{},
		descByID:   map[nodeID]descRec{},
		comments:   map[nodeID]string{},
		osCode:     map[nodeID]string{},
		osEnum:     map[nodeID]string{},
		piped:      map[nodeID]bool{},
		identKey:   map[nodeID]string{},
		canonical:  src.canonical,
		// Run-only output must compile back to the same values.
		fromBytecode: true,
		classic:      src.classic,
		host:         src.host,
		propertyRefs: map[nodeID]bool{},
	}
	return &bcBuilder{src: src, out: out, nextID: 1, nextRef: -1}
}

// node adds a synthetic syntax node.
func (b *bcBuilder) node(typ byte, children ...nodeID) nodeID {
	id := b.nextID
	b.nextID++
	b.out.nodes[id] = nodeRec{typ: typ, children: children}
	return id
}

// ref allocates a synthetic negative reference.
func (b *bcBuilder) ref() nodeID {
	r := b.nextRef
	b.nextRef--
	return r
}

// cons builds a cons chain of ids (for blocks, lists, parameter lists).
func (b *bcBuilder) cons(ids []nodeID) nodeID {
	tail := b.ref() // terminator
	for _, id := range slices.Backward(ids) {
		cell := b.nextID
		b.nextID++
		b.out.paramMap[cell] = []nodeID{id, tail}
		tail = cell
	}
	if len(ids) == 0 {
		return tail
	}
	return tail
}

// cells builds a chain of [key, value, next] cells.
func (b *bcBuilder) cells(keys, values []nodeID) nodeID {
	tail := b.ref()
	for i, key := range slices.Backward(keys) {
		cell := b.nextID
		b.nextID++
		b.out.paramMap[cell] = []nodeID{key, values[i], tail}
		tail = cell
	}
	return tail
}

// nameRef returns a reference naming an identifier.
func (b *bcBuilder) nameRef(name string) nodeID {
	r := b.ref()
	b.out.refName[r] = name
	return r
}

// termRef returns a reference for a term code.
func (b *bcBuilder) termRef(c fasCode) nodeID {
	r := b.ref()
	switch c.kind {
	case osKindEvent:
		b.out.evCode[r] = c.code
	case osKindConstant:
		b.out.osCode[r] = c.code
		b.out.osEnum[r] = c.enum
	default:
		b.out.osCode[r] = c.code
	}
	return r
}

// keyRef returns a reference for a literal used as a name: a term or an
// identifier (record keys, parameter labels, handler names).
func (b *bcBuilder) keyRef(v fasValue) nodeID {
	switch x := v.(type) {
	case fasCode:
		return b.termRef(x)
	case string:
		return b.nameRef(x)
	}
	return b.nameRef(b.src.fasString(v))
}

// constantList returns the items of a list literal that the compiler stored
// as a value: block4{count, block0{items…}}.
func constantList(x *fasBlock) ([]fasValue, bool) {
	if x.kind != 4 || len(x.items) != 2 {
		return nil, false
	}
	n, ok := x.items[0].(int)
	if ok && n == 0 && x.items[1] == nil {
		return []fasValue{}, true
	}
	items, ok2 := x.items[1].(*fasBlock)
	if !ok || !ok2 || items.kind != 0 || len(items.items) < n {
		return nil, false
	}
	return items.items[:n], true
}

// literal builds an expression node for a literal value.
func (b *bcBuilder) literal(v fasValue) nodeID {
	switch x := v.(type) {
	case int:
		r := b.ref()
		b.out.intByRef[r] = x
		return b.node(nodeLiteral, r)
	case float64:
		id := b.nextID
		b.nextID++
		b.out.realByID[id] = x
		return b.node(nodeLiteral, id)
	case bool:
		code := "fals"
		if x {
			code = "true"
		}
		return b.node(nodeLiteral, b.termRef(fasCode{kind: osKindConstant, enum: "boov", code: code}))
	case fasText:
		textID := b.nextID
		b.nextID++
		b.out.textByID[textID] = string(x)
		wrap := b.nextID
		b.nextID++
		b.out.wraps[wrap] = []nodeID{textID}
		b.out.wrapType[wrap] = wrapText
		return b.node(nodeLiteral, wrap)
	case fasCode:
		if x.kind == osKindCode {
			return b.node(nodeProp, b.termRef(x))
		}
		return b.node(nodeLiteral, b.termRef(x))
	case fasApp:
		id := b.nextID
		b.nextID++
		b.out.appByID[id] = string(x)
		return b.node(nodeLiteral, id)
	case fasDesc:
		id := b.nextID
		b.nextID++
		b.out.descByID[id] = descRec(x)
		return b.node(nodeLiteral, id)
	case string:
		return b.node(nodeVar, b.nameRef(x))
	case []fasValue:
		items := make([]nodeID, len(x))
		for i, it := range x {
			items[i] = b.literal(it)
		}
		return b.node(nodeList, b.cons(items))
	case fasBinding:
		// A record literal the compiler stored as a value.
		var keys, values []nodeID
		for i := range x.keys {
			keys = append(keys, b.keyRef(x.keys[i]))
			values = append(values, b.literal(x.values[i]))
		}
		return b.node(nodeRecord, b.cells(keys, values))
	case nil:
		return b.node(nodeLiteral, b.termRef(fasCode{kind: osKindConstant, enum: "enum", code: "msng"}))
	case *fasBlock:
		if items, ok := constantList(x); ok {
			return b.literal(items)
		}
		if id, ok := b.specBlock(x); ok {
			return id
		}
	}
	return b.node(nodeVar, b.nameRef(fmt.Sprintf("«%s»", b.src.fasString(v))))
}

// bcHandler decompiles one handler's code.
type bcHandler struct {
	b     *bcBuilder
	h     handlerCode
	prog  []instr
	index map[int]int // offset → instruction index
	// blankTails marks StoreResult, GetResult pairs already turned into a
	// trailing blank line, so an enclosing block doesn't count them again.
	blankTails map[int]bool
	// tellDepth counts the tell blocks around the code being decompiled.
	tellDepth int
	// inContinue is set while a continue's command is built.
	inContinue bool
	// emptyOf is the container of an empty list pattern, {} of desktop:
	// the compiler evaluates the container and drops it before the list.
	emptyOf nodeID
	// myDepth is 1 + the stack depth at which a my (command) starts, whose
	// me the compiler pushed and dropped (PushMe, Pop), or 0.
	myDepth int
}

// blankTail reports whether instructions j-2 and j-1 are an unclaimed
// StoreResult, GetResult pair, and claims it.
func (bh *bcHandler) blankTail(j int) bool {
	if j < 2 || bh.prog[j-1].name != "GetResult" || bh.prog[j-2].name != "StoreResult" || bh.blankTails[j-2] {
		return false
	}
	if bh.blankTails == nil {
		bh.blankTails = map[int]bool{}
	}
	bh.blankTails[j-2] = true
	return true
}

// stackVal is an operand-stack entry: an expression node, or a marker.
type stackVal struct {
	id        nodeID
	undefined bool // PushUndefined
	it        bool // PushIt: no explicit target/direct parameter
	tested    bool // the item a whose clause examines, also it
	assigned  bool // already stored by a set statement (Pop*/SetData peek)
	scriptDef bool // a script object definition (DefineActor)
	next      bool // PushNext marker for continue
	gotten    bool // evaluated by GetData (an explicit get if used as a container)
	count     int  // literal integer value, when the entry is one (-1 otherwise)
}

func (bh *bcHandler) lit(i int) fasValue {
	if i >= 0 && i < len(bh.h.literals) {
		return bh.h.literals[i]
	}
	return nil
}

// varRef returns a name reference for variable i, which is a term when the
// variable's name spells one.
func (bh *bcHandler) varRef(i int) nodeID {
	if c, ok := bh.h.varTerms[i]; ok {
		return bh.b.termRef(c)
	}
	return bh.b.nameRef(bh.varName(i))
}

func (bh *bcHandler) varName(i int) string {
	if i >= 0 && i < len(bh.h.vars) {
		return bh.h.vars[i]
	}
	return fmt.Sprintf("var%d", i)
}

// errUnsupported marks bytecode the decompiler does not handle yet.
type errUnsupported struct {
	in  instr
	why string
}

func (e errUnsupported) Error() string {
	return fmt.Sprintf("unsupported %s at %05x: %s", e.in.name, e.in.off, e.why)
}

// sharedContainer reports whether list items are properties of one and the
// same container node, as `{a, b} of x` compiles, and returns the parts.
func (b *bcBuilder) sharedContainer(items []nodeID, kept bool) ([]nodeID, nodeID, bool) {
	if len(items) < 2 && !(len(items) == 1 && kept) {
		return nil, 0, false
	}
	// The container is the nearest one that every item reaches, the node
	// that Dup copied: item 1 of l in {name, file} of item 1 of l, and r in
	// {word 1 of paragraph 1, word 2} of r.
	chain := func(id nodeID) []nodeID {
		var out []nodeID
		for range 64 {
			n := b.out.nodes[id]
			if n.typ != nodeOf || n.flags != 0 || len(n.children) != 2 {
				break
			}
			id = n.children[1]
			out = append(out, id)
		}
		return out
	}
	container := nodeID(0)
	for _, c := range chain(items[0]) {
		shared := true
		for _, it := range items[1:] {
			if !slices.Contains(chain(it), c) {
				shared = false
				break
			}
		}
		if shared {
			container = c
			break
		}
	}
	if container == 0 {
		return nil, 0, false
	}
	var parts []nodeID
	for _, id := range items {
		part, ok := b.withoutContainer(id, container)
		if !ok {
			return nil, 0, false
		}
		parts = append(parts, part)
	}
	return parts, container, true
}

// withoutContainer returns the reference id with its innermost container,
// which must be container, taken off: word 1 of paragraph 1 for word 1 of
// paragraph 1 of r.
func (b *bcBuilder) withoutContainer(id, container nodeID) (nodeID, bool) {
	n := b.out.nodes[id]
	if n.typ != nodeOf || n.flags != 0 || len(n.children) != 2 {
		return 0, false
	}
	if n.children[1] == container {
		return n.children[0], true
	}
	inner, ok := b.withoutContainer(n.children[1], container)
	if !ok {
		return 0, false
	}
	return b.node(nodeOf, n.children[0], inner), true
}

// stmtValue returns the expression for a value used as a statement: an
// evaluated reference is an explicit get (`get every mailbox of …`).
func (b *bcBuilder) stmtValue(v stackVal) nodeID {
	if n := b.out.nodes[v.id]; v.gotten && isReference(n) && !(n.typ == nodeOf && n.flags&flagAltSyntax != 0) {
		return b.node(nodeGet, v.id)
	}
	return v.id
}

// stmts decompiles instructions [lo, hi) into statement nodes.
func (bh *bcHandler) stmts(lo, hi int) ([]nodeID, error) {
	out, stack, err := bh.run(lo, hi, nil)
	if err != nil {
		return out, err
	}
	// Leftover values at a block end are the block's result expression.
	for _, v := range stack {
		if !v.undefined && !v.it && !v.assigned {
			out = append(out, bh.b.node(nodeLine, bh.b.stmtValue(v)))
		}
	}
	out = bh.foldDestructuring(out)
	out = bh.usingTermsBlocks(out)
	// A blank line or comment after a block's last statement compiles to
	// StoreResult, GetResult at the block's end.
	if j, ok := bh.index[hi]; ok && j >= 2 && bh.index[lo] <= j-2 && bh.blankTail(j) {
		out = append(out, bh.b.node(nodeLine))
	}
	return out, nil
}

// bcSim holds the operand stack and finished statements while run simulates
// a range of instructions.
type bcSim struct {
	*bcHandler
	out   []nodeID
	stack []stackVal
	pc    int
	next  int
}

func (s *bcSim) push(id nodeID) { s.stack = append(s.stack, stackVal{id: id, count: -1}) }

func (s *bcSim) pop(in instr) (stackVal, error) {
	if len(s.stack) == 0 {
		return stackVal{}, errUnsupported{in, "stack underflow"}
	}
	v := s.stack[len(s.stack)-1]
	s.stack = s.stack[:len(s.stack)-1]
	return v, nil
}

func (s *bcSim) emit(stmt nodeID) {
	s.out = append(s.out, s.b.node(nodeLine, stmt))
}

// run simulates instructions [lo, hi) starting from stack, returning the
// statements completed and the final stack.
func (bh *bcHandler) run(lo, hi int, stack []stackVal) ([]nodeID, []stackVal, error) {
	s := &bcSim{bcHandler: bh, stack: stack, pc: bh.index[lo]}
	for s.pc < len(bh.prog) && bh.prog[s.pc].off < hi {
		in := bh.prog[s.pc]
		s.next = s.pc + 1
		var err error
		switch in.name {
		case "Push0", "Push1", "Push2", "Push3", "PushMinus1", "PushTrue", "PushFalse",
			"PushLiteral", "PushLiteralExtended", "PushGlobal", "PushGlobalExtended",
			"PushMe", "PushIt", "PushNext", "GetResult", "PushUndefined", "PushEmpty":
			err = s.simPush(in)
		case "PushVariable", "PushVariableExtended", "PushParentVariable", "PopParentVariable",
			"PopGlobal", "PopGlobalExtended", "PopVariable", "PopVariableExtended", "MatchLiteral":
			err = s.simVariable(in)
		case "MakeComp", "Equal", "NotEqual", "GreaterThan", "GreaterThanOrEqual", "LessThan",
			"LessThanOrEqual", "StartsWith", "EndsWith", "Contains", "Add", "Subtract", "Multiply",
			"Divide", "Quotient", "Remainder", "Power", "Concatenate", "Coerce", "Not", "Negate",
			"And", "Or":
			err = s.simOperator(in)
		case "ObjectAliasQuote", "MakeVector", "MakeList", "MakeRecord", "MakeObjectAlias",
			"GetData", "CopyData", "SetData", "Clone":
			err = s.simReference(in)
		case "DefineActor", "EndDefineActor", "DefineProperty", "DefineProcedure":
			err = s.simScriptObject(in)
		case "PositionalMessageSend", "MessageSend", "Continue", "PositionalContinue", "Error":
			err = s.simCall(in)
		case "StoreResult", "Pop", "GCSwap", "Dup", "Return":
			err = s.simStack(in)
		case "Consider", "BeginTimeout", "BeginTransaction", "Exit", "TestIf", "Tell",
			"LinkRepeat", "ErrorHandler":
			err = s.simControl(in)
		case "Jump":
			// Structural jumps are consumed by the constructs above.
			err = errUnsupported{in, "stray jump"}
		default:
			err = errUnsupported{in, "not implemented"}
		}
		if err != nil {
			return s.out, s.stack, err
		}
		s.pc = s.next
	}
	return s.out, s.stack, nil
}

// simPush simulates the instructions that push a constant or implicit value.
func (s *bcSim) simPush(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "Push0", "Push1", "Push2", "Push3", "PushMinus1":
		v := map[string]int{"Push0": 0, "Push1": 1, "Push2": 2, "Push3": 3, "PushMinus1": -1}[name]
		s.stack = append(s.stack, stackVal{id: b.literal(v), count: v})
	case "PushTrue", "PushFalse":
		s.push(b.literal(name == "PushTrue"))
	case "PushLiteral", "PushLiteralExtended":
		v := bh.lit(in.args[len(in.args)-1])
		if blk, ok := v.(*fasBlock); ok && blk.kind == 19 {
			// The object a whose clause examines: `it`.
			s.stack = append(s.stack, stackVal{id: b.node(nodeIt), it: true, tested: true, count: -1})
			break
		}
		sv := stackVal{id: b.literal(v), count: -1}
		if n, ok := v.(int); ok {
			sv.count = n
		}
		s.stack = append(s.stack, sv)
	case "PushGlobal", "PushGlobalExtended":
		s.push(b.literal(bh.lit(in.args[len(in.args)-1])))
	case "PushMe":
		s.push(b.node(nodeMe))
	case "PushIt":
		s.stack = append(s.stack, stackVal{id: b.node(nodeIt), it: true, count: -1})
	case "PushNext":
		s.stack = append(s.stack, stackVal{next: true, count: -1})
	case "GetResult":
		// The value of the last statement (`result`), mostly consumed by
		// the implicit return at the end of a handler.
		s.stack = append(s.stack, stackVal{id: b.node(nodeVar, b.nameRef("result")), undefined: true, count: -1})
	case "PushUndefined":
		s.stack = append(s.stack, stackVal{undefined: true, count: -1})
	case "PushEmpty":
		s.push(b.node(nodeList, b.ref()))
	}
	return nil
}

// simVariable simulates reading and storing variables.
func (s *bcSim) simVariable(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "PushVariable", "PushVariableExtended":
		s.push(b.node(nodeVar, bh.varRef(in.args[len(in.args)-1])))
	case "PushParentVariable", "PopParentVariable":
		// Operands: scope level and index into that script object's names.
		name := bh.parentName(in.args[0], in.args[1])
		target := b.node(nodeVar, b.nameRef(name))
		if in.name == "PushParentVariable" {
			s.push(target)
			break
		}
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		if n, ok := b.out.nodes[v.id]; ok && n.typ == nodeCopy { // copy x to …
			s.emit(b.node(nodeCopy, child0(n), target))
		} else {
			s.emit(b.node(nodeSet, v.id, target))
		}
		s.stack = append(s.stack, stackVal{id: v.id, assigned: true, count: -1})
	case "PopGlobal", "PopGlobalExtended", "PopVariable", "PopVariableExtended":
		// Stores the top of the stack without popping it.
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		s.stack = append(s.stack, stackVal{id: v.id, assigned: true, count: -1})
		var target nodeID
		if strings.HasPrefix(name, "PopGlobal") {
			target = b.literal(bh.lit(in.args[len(in.args)-1]))
		} else {
			target = b.node(nodeVar, bh.varRef(in.args[len(in.args)-1]))
		}
		if v.scriptDef {
			s.emit(v.id) // script name … end script
		} else if n, ok := b.out.nodes[v.id]; ok && n.typ == nodeCopy { // copy x to …
			s.emit(b.node(nodeCopy, child0(n), target))
			// Old compilers write Clone Dup Pop: the copy's value stays
			// as the result, and is the same statement.
			for i := range s.stack {
				if s.stack[i].id == v.id {
					s.stack[i].assigned = true
				}
			}
		} else {
			s.emit(b.node(nodeSet, v.id, target))
		}
	case "MatchLiteral":
		// A literal in a destructuring pattern: set {a, 5} to x.
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		s.stack = append(s.stack, stackVal{id: v.id, assigned: true, count: -1})
		s.emit(b.node(nodeSet, v.id, b.literal(bh.lit(in.args[0]))))
	}
	return nil
}

// simOperator simulates comparisons, arithmetic and boolean operators.
func (s *bcSim) simOperator(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "MakeComp":
		r, err := s.pop(in)
		if err != nil {
			return err
		}
		kind := in.args[0]
		r.id = b.stmtValue(r)
		if kind == 11 { // not
			s.push(b.node(nodeNot, r.id))
			break
		}
		l, err := s.pop(in)
		if err != nil {
			return err
		}
		l.id = b.stmtValue(l)
		ops := []string{"Equal", "NotEqual", "GreaterThan", "GreaterThanOrEqual", "LessThan",
			"LessThanOrEqual", "StartsWith", "EndsWith", "Contains"}
		switch {
		case kind < len(ops):
			s.push(b.node(binaryNodeType[ops[kind]], l.id, r.id))
		case kind == 9:
			s.push(b.node(nodeAnd, l.id, r.id))
		case kind == 10:
			s.push(b.node(nodeOr, l.id, r.id))
		default:
			return errUnsupported{in, fmt.Sprintf("comparison kind %d", kind)}
		}
	case "Not", "Negate":
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		typ := byte(nodeNot)
		if name == "Negate" {
			typ = nodeNegate
		}
		s.push(b.node(typ, b.stmtValue(v))) // not (get x of y)
	case "And", "Or":
		left, err := s.pop(in)
		if err != nil {
			return err
		}
		end := in.jumpTarget(in.args[0])
		right, err := bh.expr(in.off+in.size, end)
		if err != nil {
			return err
		}
		typ := byte(nodeAnd)
		if name == "Or" {
			typ = nodeOr
		}
		s.push(b.node(typ, left.id, stripBoolCoerce(b, right)))
		s.next = bh.index[end]
	default:
		r, err := s.pop(in)
		if err != nil {
			return err
		}
		l, err := s.pop(in)
		if err != nil {
			return err
		}
		// Operators evaluate references themselves, so a GetData on an
		// operand is an explicit get: x div (get y's mask).
		s.push(b.node(binaryNodeType[name], b.stmtValue(l), b.stmtValue(r)))
	}
	return nil
}

// simReference simulates object references, lists, records and assignments
// through references.
func (s *bcSim) simReference(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "ObjectAliasQuote":
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		s.push(b.node(nodeRefTo, v.id))
	case "CopyData": // copy value to reference
		ref, err := s.pop(in)
		if err != nil {
			return err
		}
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		s.emit(b.node(nodeCopy, v.id, ref.id))
		s.stack = append(s.stack, stackVal{id: v.id, assigned: true, count: -1})
	case "GetData":
		// Evaluating a reference: transparent in source, unless the value
		// then serves as a container (an explicit `get`).
		if n := len(s.stack); n > 0 {
			if s.stack[n-1].gotten {
				// Evaluated twice: set x to get properties.
				s.stack[n-1].id = b.node(nodeGet, s.stack[n-1].id)
			}
			s.stack[n-1].gotten = true
		}
	case "MakeVector", "MakeList":
		n, err := s.pop(in)
		if err != nil || n.count < 0 || n.count > len(s.stack) {
			return errUnsupported{in, "list size"}
		}
		items := make([]nodeID, n.count)
		for i := n.count - 1; i >= 0; i-- {
			v, _ := s.pop(in)
			items[i] = v.id
		}
		if c := bh.emptyOf; c != 0 && n.count == 0 && name == "MakeVector" {
			bh.emptyOf = 0
			s.push(b.node(nodeOf, b.node(nodeList, b.ref()), c))
			break
		}
		// {name} of x keeps x on the stack like {name, artist} of x, and
		// drops it with GCSwap and Pop before the count.
		kept := s.pc >= 3 && bh.prog[s.pc-3].name == "GCSwap" && bh.prog[s.pc-2].name == "Pop"
		if parts, container, ok := b.sharedContainer(items, kept); ok {
			// {name, artist} of current track: one container, kept on
			// the stack with Dup and GCSwap.
			kind := byte(nodeList)
			if name == "MakeList" && !b.src.legacy {
				kind = nodeLinkedList // [name, artist] of current track
			}
			s.push(b.node(nodeOf, b.node(kind, b.cons(parts)), container))
			break
		}
		if name == "MakeList" && !b.src.legacy { // AppleScript 1.0 made every list this way
			s.push(b.node(nodeLinkedList, b.cons(items))) // written with brackets: ["a"]
			break
		}
		s.push(b.node(nodeList, b.cons(items)))
	case "MakeRecord":
		n, err := s.pop(in)
		if err != nil || n.count < 0 || n.count > len(s.stack) || n.count%2 != 0 {
			return errUnsupported{in, "record size"}
		}
		keys := make([]nodeID, n.count/2)
		values := make([]nodeID, n.count/2)
		for i := n.count/2 - 1; i >= 0; i-- {
			v, _ := s.pop(in)
			k, _ := s.pop(in)
			values[i] = v.id
			keys[i] = bh.keyOf(k.id)
		}
		kept := s.pc >= 3 && bh.prog[s.pc-3].name == "GCSwap" && bh.prog[s.pc-2].name == "Pop"
		if parts, container, ok := b.sharedContainer(values, kept); ok {
			s.push(b.node(nodeOf, b.node(nodeRecord, b.cells(keys, parts)), container)) // {ids:id} of notes
			break
		}
		s.push(b.node(nodeRecord, b.cells(keys, values)))
	case "MakeObjectAlias":
		ref, err := bh.objectAlias(in, &s.stack)
		if err != nil {
			return err
		}
		s.push(ref)
	case "Clone":
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		s.push(b.node(nodeCopy, v.id)) // completed by the Pop that follows
	case "SetData":
		ref, err := s.pop(in)
		if err != nil {
			return err
		}
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		value := b.stmtValue(v) // set x's y to (get z of w): a reference is set as is
		s.emit(b.node(nodeSet, value, ref.id))
		s.stack = append(s.stack, stackVal{id: value, assigned: true, count: -1})
	}
	return nil
}

// simScriptObject simulates script object and handler definitions.
func (s *bcSim) simScriptObject(in instr) error {
	b, bh := s.b, s.bcHandler
	switch in.name {
	case "DefineActor":
		// [name, parent] DefineActor script-literal … EndDefineActor
		if _, err := s.pop(in); err != nil { // parent
			return err
		}
		nameVal, err := s.pop(in)
		if err != nil {
			return err
		}
		var inner []nodeID
		blk, _ := bh.lit(in.args[0]).(*fasBlock)
		// The object's code sees this handler's variables one level up.
		b.scopes = append(b.scopes, bh.h.vars)
		switch {
		case blk != nil && blk.kind == 15 && len(blk.items) >= 4:
			inner, err = b.scriptItems(blk.items[3], false, blk.items[2])
		case blk != nil && (blk.kind == 16 || blk.kind == 17):
			// An init handler builds the object: property assignments and
			// DefineProcedure for its handlers.
			inner, err = b.scriptInit(blk)
		default:
			err = errUnsupported{in, "script object literal"}
		}
		b.scopes = b.scopes[:len(b.scopes)-1]
		if err != nil {
			return err
		}
		name := bh.keyOf(nameVal.id)
		if n := b.out.nodes[nameVal.id]; nameVal.undefined || n.typ == nodeLiteral && b.out.osCode[child0(n)] == "msng" {
			name = b.ref() // an anonymous script object
		}
		obj := b.node(nodeScript, name, b.node(nodeBlock, b.cons(inner)))
		s.stack = append(s.stack, stackVal{id: obj, scriptDef: true, count: -1})
	case "DefineProperty": // property <var> : value (the unnamed var is parent)
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		// The operand is a literal naming the property, usually parent.
		key := b.termRef(fasCode{kind: osKindCode, code: "pare"})
		if lit := bh.lit(in.args[0]); lit != nil {
			key = b.keyRef(lit)
		}
		s.emit(b.node(nodeProperty, key, v.id))
		s.stack = append(s.stack, stackVal{id: v.id, assigned: true, count: -1})
	case "DefineProcedure":
		blk, ok := bh.lit(in.args[0]).(*fasBlock)
		h, ok2 := b.src.handlerFrom(blk)
		if !ok || !ok2 {
			return errUnsupported{in, "handler literal"}
		}
		b.scopes = append(b.scopes, bh.h.vars) // one level up from the new handler
		saved := b.prior
		b.prior = maps.Clone(saved)
		for _, p := range bh.prog[:s.pc] {
			if strings.HasPrefix(p.name, "PopVariable") {
				b.prior[strings.ToLower(bh.h.vars[p.args[len(p.args)-1]])] = true // a property of the script object
			}
		}
		def, err := b.handlerDef(h, blk, false)
		b.prior = saved
		b.scopes = b.scopes[:len(b.scopes)-1]
		if err != nil {
			return err
		}
		s.out = append(s.out, def, b.node(nodeLine))
	}
	return nil
}

// simCall simulates message sends, continue and error commands.
func (s *bcSim) simCall(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "Continue", "PositionalContinue":
		// [target, args…, count, PushNext, PushIt] → continue handler(…);
		// a direct parameter takes PushIt's place.
		var direct *stackVal
		if n := len(s.stack); n >= 2 && s.stack[n-2].next && !s.stack[n-1].it && !s.stack[n-1].next {
			direct = &s.stack[n-1]
			s.stack = s.stack[:n-1]
		}
		for len(s.stack) > 0 && (s.stack[len(s.stack)-1].it || s.stack[len(s.stack)-1].next) {
			s.stack = s.stack[:len(s.stack)-1]
		}
		var call nodeID
		var err error
		fake := instr{off: in.off, name: map[string]string{"Continue": "MessageSend", "PositionalContinue": "PositionalMessageSend"}[name], args: in.args}
		s.stack = append(slices.Clip(s.stack), s.stack...)[:len(s.stack)]
		if name == "Continue" {
			bh.inContinue = true // continue current date, not my (current date)
			call, err = bh.messageSend(fake, &s.stack)
			bh.inContinue = false
		} else {
			call, err = bh.positionalCall(fake, &s.stack)
		}
		if err != nil {
			return err
		}
		if cn := b.out.nodes[call]; cn.typ == nodeCall && len(cn.children) > 1 {
			if d := b.out.nodes[cn.children[1]]; direct != nil {
				cn.children[1] = direct.id
				b.out.nodes[call] = cn
			} else if d.typ == nodeMe {
				cn.children[1] = b.ref() // the implicit `me` target
				b.out.nodes[call] = cn
			}
		}
		if cn := b.out.nodes[call]; cn.typ == nodeOf {
			call = child0(cn) // drop `of me`
		}
		s.push(b.node(nodeContinue, call))
	case "PositionalMessageSend":
		call, err := bh.positionalCall(in, &s.stack)
		if err != nil {
			return err
		}
		s.push(call)
	case "MessageSend":
		call, err := bh.messageSend(in, &s.stack)
		if err != nil {
			return err
		}
		s.push(call)
	case "Error":
		v, err := bh.errorCommand(in, &s.stack)
		if err != nil {
			return err
		}
		s.emit(v)
	}
	return nil
}

// simStack simulates stack housekeeping and returns.
func (s *bcSim) simStack(in instr) error {
	b, bh := s.b, s.bcHandler
	switch in.name {
	case "StoreResult":
		if len(s.stack) > 0 {
			v, _ := s.pop(in)
			if !v.undefined && !v.assigned {
				s.emit(b.stmtValue(v))
			}
		}
	case "Pop":
		if len(s.stack) > 0 {
			if s.pc > 0 && strings.HasPrefix(bh.prog[s.pc-1].name, "PushLiteral") {
				if _, app := bh.lit(bh.prog[s.pc-1].args[len(bh.prog[s.pc-1].args)-1]).(fasApp); app {
					// using terms from application …: the compiler only
					// loads the terms. The block runs to the end of this one.
					s.emit(b.node(nodeUsingTerms, 0, s.stack[len(s.stack)-1].id))
				}
			}
			if top := s.stack[len(s.stack)-1]; s.pc+2 < len(bh.prog) && bh.prog[s.pc+1].name == "Push0" && bh.prog[s.pc+2].name == "MakeVector" && !top.gotten && isReference(b.out.nodes[top.id]) {
				bh.emptyOf = top.id // {} of desktop
			}
			if top := s.stack[len(s.stack)-1]; s.pc > 0 && bh.prog[s.pc-1].name == "PushMe" && b.out.nodes[top.id].typ == nodeMe {
				// my (display dialog "a"): the command that follows, whose
				// value takes this place on the stack, is sent to me.
				bh.myDepth = len(s.stack)
			}
			s.stack = s.stack[:len(s.stack)-1]
		}
	case "GCSwap":
		if n := len(s.stack); n >= 2 {
			s.stack[n-1], s.stack[n-2] = s.stack[n-2], s.stack[n-1]
		} else {
			return errUnsupported{in, "swap on short stack"}
		}
	case "Dup":
		if len(s.stack) == 0 {
			return errUnsupported{in, "dup on empty stack"}
		}
		top := &s.stack[len(s.stack)-1]
		if s.pc+2 < len(bh.prog) && bh.prog[s.pc+2].name == "GCSwap" {
			top.id = b.stmtValue(*top) // text 1 thru 2 of (get name)
		}
		top.gotten = false // evaluated once for a destructuring set
		s.stack = append(s.stack, s.stack[len(s.stack)-1])
	case "Return":
		if in.off+in.size == len(bh.h.code) {
			// The implicit return that ends every handler. A pending
			// value (a tail call such as `continue beep`) is a statement.
			for _, v := range s.stack {
				if !v.undefined && !v.assigned && !v.it && !v.next {
					s.emit(b.stmtValue(v))
				}
			}
			s.stack = nil
			break
		}
		if len(s.stack) > 0 {
			v, _ := s.pop(in)
			s.emit(b.node(nodeReturn, v.id))
		} else {
			s.emit(b.node(nodeReturn))
		}
	}
	return nil
}

// simControl simulates the instructions that open a block or control flow
// construct, and resumes after it.
func (s *bcSim) simControl(in instr) error {
	b, bh := s.b, s.bcHandler
	switch name := in.name; name {
	case "Consider":
		ignoring, err := s.pop(in)
		if err != nil {
			return err
		}
		considering, err := s.pop(in)
		if err != nil {
			return err
		}
		stmt, resume, err := bh.considerStmt(s.pc, considering, ignoring)
		if err != nil {
			return err
		}
		s.emit(stmt)
		s.next = resume
	case "BeginTimeout", "BeginTransaction":
		v, err := s.pop(in)
		if err != nil {
			return err
		}
		endName := map[string]string{"BeginTimeout": "EndTimeout", "BeginTransaction": "EndTransaction"}[name]
		j, err := bh.matching(s.pc, name, endName)
		if err != nil {
			return err
		}
		body, err := bh.body(in.off+in.size, bh.prog[j].off)
		if err != nil {
			return err
		}
		if name == "BeginTimeout" {
			s.emit(b.node(nodeTimeout, body, v.id))
		} else {
			session := b.ref()
			if !v.undefined {
				session = v.id
			}
			s.emit(b.node(nodeTransaction, body, session))
		}
		s.next = j + 1
	case "Exit":
		s.emit(b.node(nodeExitRepeat))
	case "TestIf":
		stmt, resume, err := bh.ifStmt(s.pc, &s.stack)
		if err != nil {
			return err
		}
		s.emit(stmt)
		s.next = resume
	case "Tell":
		stmt, resume, isExpr, err := bh.tellStmt(s.pc, &s.stack)
		if err != nil {
			return err
		}
		if isExpr {
			s.push(stmt) // (tell x to expr) used as a value
		} else {
			s.emit(stmt)
		}
		s.next = resume
	case "LinkRepeat":
		stmt, resume, err := bh.repeatStmt(s.pc)
		if err != nil {
			return err
		}
		s.emit(stmt)
		s.next = resume
	case "ErrorHandler":
		stmt, resume, err := bh.tryStmt(s.pc)
		if err != nil {
			return err
		}
		s.emit(stmt)
		s.next = resume
	}
	return nil
}

// expr decompiles [lo, hi) as a single expression.
func (bh *bcHandler) expr(lo, hi int) (nodeID, error) {
	stmts, err := bh.stmts(lo, hi)
	if err != nil {
		return 0, err
	}
	if len(stmts) != 1 {
		return 0, fmt.Errorf("expected one expression in %05x-%05x, got %d", lo, hi, len(stmts))
	}
	return child0(bh.b.out.nodes[stmts[0]]), nil
}

// stripBoolCoerce removes the `as boolean` the compiler appends to the right
// operand of and/or.
func stripBoolCoerce(b *bcBuilder, id nodeID) nodeID {
	n := b.out.nodes[id]
	if n.typ == nodeCoerce && len(n.children) == 2 {
		if cls := b.out.nodes[n.children[1]]; b.out.osCode[child0(cls)] == "bool" {
			return n.children[0]
		}
	}
	return id
}

// keyOf turns a pushed literal node into a name reference (record keys,
// parameter labels).
func (bh *bcHandler) keyOf(id nodeID) nodeID {
	n := bh.b.out.nodes[id]
	if (n.typ == nodeProp || n.typ == nodeLiteral || n.typ == nodeVar) && len(n.children) == 1 && n.children[0] < 0 {
		return n.children[0]
	}
	return bh.b.nameRef("<key>")
}

var binaryNodeType = map[string]byte{
	"Equal": nodeEq, "NotEqual": nodeNE, "GreaterThan": nodeGT, "GreaterThanOrEqual": nodeGE, "LessThan": nodeLT,
	"LessThanOrEqual": nodeLE, "StartsWith": nodeStartsWith, "EndsWith": nodeEndsWith, "Contains": nodeContains, "Add": nodeAdd,
	"Subtract": nodeSub, "Multiply": nodeMul, "Divide": nodeDiv, "Quotient": nodeIntDiv, "Remainder": nodeMod, "Power": nodePow,
	"Concatenate": nodeConcat, "Coerce": nodeCoerce,
}

// isReference reports whether n is an object reference (rather than a call
// or literal), which only an explicit get evaluates as a statement.
func isReference(n nodeRec) bool {
	switch n.typ {
	case nodeOf, nodeProp, nodeEvery, nodeSome, nodeIndex, nodeKey, nodeWhose, nodeRange:
		return true
	}
	return false
}

// stmtValue returns the expression of an expression statement, looking
// through an explicit get.
// usingTermsBlocks turns each `using terms from` marker into a block that
// holds the statements after it.
func (bh *bcHandler) usingTermsBlocks(stmts []nodeID) []nodeID {
	b := bh.b
	for k, stmt := range slices.Backward(stmts) {
		w := b.out.nodes[child0(b.out.nodes[stmt])]
		if w.typ != nodeUsingTerms || len(w.children) != 2 || w.children[0] != 0 {
			continue
		}
		body := append([]nodeID(nil), stmts[k+1:]...)
		w.children[0] = b.node(nodeBlock, b.cons(body))
		b.out.nodes[child0(b.out.nodes[stmt])] = w
		stmts = stmts[:k+1]
	}
	return stmts
}

// isValue reports whether statement stmt is the value x on its own,
// possibly under an explicit get.
func (bh *bcHandler) isValue(stmt, x nodeID) bool {
	return child0(bh.b.out.nodes[stmt]) == x || bh.stmtValue(stmt) == x
}

func (bh *bcHandler) stmtValue(stmt nodeID) nodeID {
	v := child0(bh.b.out.nodes[stmt])
	if n := bh.b.out.nodes[v]; n.typ == nodeGet {
		return child0(n)
	}
	return v
}

// consumesValue reports whether the instruction following a construct means
// the construct's value is used as an operand, i.e. it is not a statement or
// block boundary.
func consumesValue(name string) bool {
	switch name {
	case "StoreResult", "Pop", "Return", "GetResult", "Jump", "Exit", "LinkRepeat",
		"EndTell", "EndErrorHandler", "EndConsider", "EndTimeout", "EndTransaction",
		"ErrorHandler", "Tell", "Consider", "BeginTimeout", "BeginTransaction",
		"EndDefineActor", "DefineProcedure", "Dup", "HandleError":
		return false
	}
	return true
}
