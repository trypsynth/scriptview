package scpt

import (
	"fmt"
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
	// prior holds the properties written so far, which the handlers after
	// them see.
	prior map[string]bool
	// emittedScripts names the script objects and handlers already written,
	// so another property holding the same one refers to it by name.
	emittedScripts map[*fasBlock]fasValue
}

func newBCBuilder(src *decompState) *bcBuilder {
	out := &decompState{
		nodes:     map[nodeID]nodeRec{},
		refName:   map[nodeID]string{},
		intByRef:  map[nodeID]int{},
		textByID:  map[nodeID]string{},
		paramMap:  map[nodeID][]nodeID{},
		wraps:     map[nodeID][]nodeID{},
		wrapType:  map[nodeID]byte{},
		appByID:   map[nodeID]string{},
		evCode:    map[nodeID]string{},
		realByID:  map[nodeID]float64{},
		descByID:  map[nodeID]descRec{},
		comments:  map[nodeID]string{},
		osCode:    map[nodeID]string{},
		osEnum:    map[nodeID]string{},
		piped:     map[nodeID]bool{},
		canonical: src.canonical,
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
func (b *bcBuilder) sharedContainer(items []nodeID) ([]nodeID, nodeID, bool) {
	if len(items) < 2 {
		return nil, 0, false
	}
	var parts []nodeID
	container := nodeID(0)
	for _, id := range items {
		n := b.out.nodes[id]
		if n.typ != nodeOf || n.flags != 0 || len(n.children) != 2 || container != 0 && n.children[1] != container {
			return nil, 0, false
		}
		container = n.children[1]
		parts = append(parts, n.children[0])
	}
	return parts, container, true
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

// run simulates instructions [lo, hi) starting from stack, returning the
// statements completed and the final stack.
func (bh *bcHandler) run(lo, hi int, stack []stackVal) ([]nodeID, []stackVal, error) {
	var out []nodeID
	b := bh.b
	push := func(id nodeID) { stack = append(stack, stackVal{id: id, count: -1}) }
	pop := func(in instr) (stackVal, error) {
		if len(stack) == 0 {
			return stackVal{}, errUnsupported{in, "stack underflow"}
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v, nil
	}
	emit := func(stmt nodeID) {
		out = append(out, b.node(nodeLine, stmt))
	}
	pc := bh.index[lo]
	for pc < len(bh.prog) && bh.prog[pc].off < hi {
		in := bh.prog[pc]
		next := pc + 1
		switch name := in.name; name {
		case "Push0", "Push1", "Push2", "Push3", "PushMinus1":
			v := map[string]int{"Push0": 0, "Push1": 1, "Push2": 2, "Push3": 3, "PushMinus1": -1}[name]
			stack = append(stack, stackVal{id: b.literal(v), count: v})
		case "PushTrue", "PushFalse":
			push(b.literal(name == "PushTrue"))
		case "PushLiteral", "PushLiteralExtended":
			v := bh.lit(in.args[len(in.args)-1])
			if blk, ok := v.(*fasBlock); ok && blk.kind == 19 {
				// The object a whose clause examines: `it`.
				stack = append(stack, stackVal{id: b.node(nodeIt), it: true, count: -1})
				break
			}
			sv := stackVal{id: b.literal(v), count: -1}
			if n, ok := v.(int); ok {
				sv.count = n
			}
			stack = append(stack, sv)
		case "PushGlobal", "PushGlobalExtended":
			push(b.literal(bh.lit(in.args[len(in.args)-1])))
		case "PushVariable", "PushVariableExtended":
			push(b.node(nodeVar, bh.varRef(in.args[len(in.args)-1])))
		case "PushParentVariable", "PopParentVariable":
			// Operands: scope level and index into that script object's names.
			name := bh.parentName(in.args[0], in.args[1])
			target := b.node(nodeVar, b.nameRef(name))
			if in.name == "PushParentVariable" {
				push(target)
				break
			}
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			if n, ok := b.out.nodes[v.id]; ok && n.typ == nodeCopy { // copy x to …
				emit(b.node(nodeCopy, child0(n), target))
			} else {
				emit(b.node(nodeSet, v.id, target))
			}
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
		case "ObjectAliasQuote":
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			push(b.node(nodeRefTo, v.id))
		case "MakeComp":
			r, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			kind := in.args[0]
			if kind == 11 { // not
				push(b.node(nodeNot, r.id))
				break
			}
			l, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			ops := []string{"Equal", "NotEqual", "GreaterThan", "GreaterThanOrEqual", "LessThan",
				"LessThanOrEqual", "StartsWith", "EndsWith", "Contains"}
			switch {
			case kind < len(ops):
				push(b.node(binaryNodeType[ops[kind]], l.id, r.id))
			case kind == 9:
				push(b.node(nodeAnd, l.id, r.id))
			case kind == 10:
				push(b.node(nodeOr, l.id, r.id))
			default:
				return out, stack, errUnsupported{in, fmt.Sprintf("comparison kind %d", kind)}
			}
		case "Consider":
			ignoring, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			considering, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			stmt, resume, err := bh.considerStmt(pc, considering, ignoring)
			if err != nil {
				return out, stack, err
			}
			emit(stmt)
			next = resume
		case "BeginTimeout", "BeginTransaction":
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			endName := map[string]string{"BeginTimeout": "EndTimeout", "BeginTransaction": "EndTransaction"}[name]
			j, err := bh.matching(pc, name, endName)
			if err != nil {
				return out, stack, err
			}
			body, err := bh.body(in.off+in.size, bh.prog[j].off)
			if err != nil {
				return out, stack, err
			}
			if name == "BeginTimeout" {
				emit(b.node(nodeTimeout, body, v.id))
			} else {
				session := b.ref()
				if !v.undefined {
					session = v.id
				}
				emit(b.node(nodeTransaction, body, session))
			}
			next = j + 1
		case "PushMe":
			push(b.node(nodeMe))
		case "PushIt":
			stack = append(stack, stackVal{id: b.node(nodeIt), it: true, count: -1})
		case "CopyData": // copy value to reference
			ref, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			emit(b.node(nodeCopy, v.id, ref.id))
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
		case "DefineActor":
			// [name, parent] DefineActor script-literal … EndDefineActor
			if _, err := pop(in); err != nil { // parent
				return out, stack, err
			}
			nameVal, err := pop(in)
			if err != nil {
				return out, stack, err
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
				return out, stack, err
			}
			name := bh.keyOf(nameVal.id)
			if n := b.out.nodes[nameVal.id]; nameVal.undefined || n.typ == nodeLiteral && b.out.osCode[child0(n)] == "msng" {
				name = b.ref() // an anonymous script object
			}
			obj := b.node(nodeScript, name, b.node(nodeBlock, b.cons(inner)))
			stack = append(stack, stackVal{id: obj, scriptDef: true, count: -1})
		case "EndDefineActor":
		case "DefineProperty": // property <var> : value (the unnamed var is parent)
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			// The operand is a literal naming the property, usually parent.
			key := b.termRef(fasCode{kind: osKindCode, code: "pare"})
			if lit := bh.lit(in.args[0]); lit != nil {
				key = b.keyRef(lit)
			}
			emit(b.node(nodeProperty, key, v.id))
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
		case "DefineProcedure":
			blk, ok := bh.lit(in.args[0]).(*fasBlock)
			h, ok2 := b.src.handlerFrom(blk)
			if !ok || !ok2 {
				return out, stack, errUnsupported{in, "handler literal"}
			}
			b.scopes = append(b.scopes, bh.h.vars) // one level up from the new handler
			def, err := b.handlerDef(h, blk)
			b.scopes = b.scopes[:len(b.scopes)-1]
			if err != nil {
				return out, stack, err
			}
			out = append(out, def, b.node(nodeLine))
		case "PushNext":
			stack = append(stack, stackVal{next: true, count: -1})
		case "Continue", "PositionalContinue":
			// [target, args…, count, PushNext, PushIt] → continue handler(…);
			// a direct parameter takes PushIt's place.
			var direct *stackVal
			if n := len(stack); n >= 2 && stack[n-2].next && !stack[n-1].it && !stack[n-1].next {
				direct = &stack[n-1]
				stack = stack[:n-1]
			}
			for len(stack) > 0 && (stack[len(stack)-1].it || stack[len(stack)-1].next) {
				stack = stack[:len(stack)-1]
			}
			var call nodeID
			var err error
			fake := instr{off: in.off, name: map[string]string{"Continue": "MessageSend", "PositionalContinue": "PositionalMessageSend"}[name], args: in.args}
			stack = append(slices.Clip(stack), stack...)[:len(stack)]
			if name == "Continue" {
				call, err = bh.messageSend(fake, &stack)
			} else {
				call, err = bh.positionalCall(fake, &stack)
			}
			if err != nil {
				return out, stack, err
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
			push(b.node(nodeContinue, call))
		case "GetResult":
			// The value of the last statement (`result`), mostly consumed by
			// the implicit return at the end of a handler.
			stack = append(stack, stackVal{id: b.node(nodeVar, b.nameRef("result")), undefined: true, count: -1})
		case "PushUndefined":
			stack = append(stack, stackVal{undefined: true, count: -1})
		case "PushEmpty":
			push(b.node(nodeList, b.ref()))
		case "GetData":
			// Evaluating a reference: transparent in source, unless the value
			// then serves as a container (an explicit `get`).
			if n := len(stack); n > 0 {
				if stack[n-1].gotten {
					// Evaluated twice: set x to get properties.
					stack[n-1].id = b.node(nodeGet, stack[n-1].id)
				}
				stack[n-1].gotten = true
			}
		case "Equal", "NotEqual", "GreaterThan", "GreaterThanOrEqual", "LessThan", "LessThanOrEqual",
			"StartsWith", "EndsWith", "Contains", "Add", "Subtract", "Multiply", "Divide", "Quotient",
			"Remainder", "Power", "Concatenate", "Coerce":
			r, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			l, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			// Operators evaluate references themselves, so a GetData on an
			// operand is an explicit get: x div (get y's mask).
			push(b.node(binaryNodeType[name], b.stmtValue(l), b.stmtValue(r)))
		case "Not", "Negate":
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			typ := byte(nodeNot)
			if name == "Negate" {
				typ = nodeNegate
			}
			push(b.node(typ, v.id))
		case "And", "Or":
			left, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			end := in.jumpTarget(in.args[0])
			right, err := bh.expr(in.off+in.size, end)
			if err != nil {
				return out, stack, err
			}
			typ := byte(nodeAnd)
			if name == "Or" {
				typ = nodeOr
			}
			push(b.node(typ, left.id, stripBoolCoerce(b, right)))
			next = bh.index[end]
		case "MakeVector", "MakeList":
			n, err := pop(in)
			if err != nil || n.count < 0 || n.count > len(stack) {
				return out, stack, errUnsupported{in, "list size"}
			}
			items := make([]nodeID, n.count)
			for i := n.count - 1; i >= 0; i-- {
				v, _ := pop(in)
				items[i] = v.id
			}
			if parts, container, ok := b.sharedContainer(items); ok {
				// {name, artist} of current track: one container, kept on
				// the stack with Dup and GCSwap.
				kind := byte(nodeList)
				if name == "MakeList" && !b.src.legacy {
					kind = nodeLinkedList // [name, artist] of current track
				}
				push(b.node(nodeOf, b.node(kind, b.cons(parts)), container))
				break
			}
			if name == "MakeList" && !b.src.legacy { // AppleScript 1.0 made every list this way
				push(b.node(nodeLinkedList, b.cons(items))) // written with brackets: ["a"]
				break
			}
			push(b.node(nodeList, b.cons(items)))
		case "MakeRecord":
			n, err := pop(in)
			if err != nil || n.count < 0 || n.count > len(stack) || n.count%2 != 0 {
				return out, stack, errUnsupported{in, "record size"}
			}
			keys := make([]nodeID, n.count/2)
			values := make([]nodeID, n.count/2)
			for i := n.count/2 - 1; i >= 0; i-- {
				v, _ := pop(in)
				k, _ := pop(in)
				values[i] = v.id
				keys[i] = bh.keyOf(k.id)
			}
			push(b.node(nodeRecord, b.cells(keys, values)))
		case "MakeObjectAlias":
			ref, err := bh.objectAlias(in, &stack)
			if err != nil {
				return out, stack, err
			}
			push(ref)
		case "PopGlobal", "PopGlobalExtended", "PopVariable", "PopVariableExtended":
			// Stores the top of the stack without popping it.
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
			var target nodeID
			if strings.HasPrefix(name, "PopGlobal") {
				target = b.literal(bh.lit(in.args[len(in.args)-1]))
			} else {
				target = b.node(nodeVar, bh.varRef(in.args[len(in.args)-1]))
			}
			if v.scriptDef {
				emit(v.id) // script name … end script
			} else if n, ok := b.out.nodes[v.id]; ok && n.typ == nodeCopy { // copy x to …
				emit(b.node(nodeCopy, child0(n), target))
				// Old compilers write Clone Dup Pop: the copy's value stays
				// as the result, and is the same statement.
				for i := range stack {
					if stack[i].id == v.id {
						stack[i].assigned = true
					}
				}
			} else {
				emit(b.node(nodeSet, v.id, target))
			}
		case "MatchLiteral":
			// A literal in a destructuring pattern: set {a, 5} to x.
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
			emit(b.node(nodeSet, v.id, b.literal(bh.lit(in.args[0]))))
		case "Clone":
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			push(b.node(nodeCopy, v.id)) // completed by the Pop that follows
		case "SetData":
			ref, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			v, err := pop(in)
			if err != nil {
				return out, stack, err
			}
			emit(b.node(nodeSet, v.id, ref.id))
			stack = append(stack, stackVal{id: v.id, assigned: true, count: -1})
		case "StoreResult":
			if len(stack) > 0 {
				v, _ := pop(in)
				if !v.undefined && !v.assigned {
					emit(b.stmtValue(v))
				}
			}
		case "Pop":
			if len(stack) > 0 {
				if pc > 0 && strings.HasPrefix(bh.prog[pc-1].name, "PushLiteral") {
					if _, app := bh.lit(bh.prog[pc-1].args[len(bh.prog[pc-1].args)-1]).(fasApp); app {
						// using terms from application …: the compiler only
						// loads the terms. The block runs to the end of this one.
						emit(b.node(nodeUsingTerms, 0, stack[len(stack)-1].id))
					}
				}
				stack = stack[:len(stack)-1]
			}
		case "GCSwap":
			if n := len(stack); n >= 2 {
				stack[n-1], stack[n-2] = stack[n-2], stack[n-1]
			} else {
				return out, stack, errUnsupported{in, "swap on short stack"}
			}
		case "Dup":
			if len(stack) == 0 {
				return out, stack, errUnsupported{in, "dup on empty stack"}
			}
			stack[len(stack)-1].gotten = false // evaluated once for a destructuring set
			stack = append(stack, stack[len(stack)-1])
		case "Return":
			if in.off+in.size == len(bh.h.code) {
				// The implicit return that ends every handler. A pending
				// value (a tail call such as `continue beep`) is a statement.
				for _, v := range stack {
					if !v.undefined && !v.assigned && !v.it && !v.next {
						emit(b.stmtValue(v))
					}
				}
				stack = nil
				break
			}
			if len(stack) > 0 {
				v, _ := pop(in)
				emit(b.node(nodeReturn, v.id))
			} else {
				emit(b.node(nodeReturn))
			}
		case "PositionalMessageSend":
			call, err := bh.positionalCall(in, &stack)
			if err != nil {
				return out, stack, err
			}
			push(call)
		case "MessageSend":
			call, err := bh.messageSend(in, &stack)
			if err != nil {
				return out, stack, err
			}
			push(call)
		case "Error":
			v, err := bh.errorCommand(in, &stack)
			if err != nil {
				return out, stack, err
			}
			emit(v)
		case "Exit":
			emit(b.node(nodeExitRepeat))
		case "TestIf":
			stmt, resume, err := bh.ifStmt(pc, &stack)
			if err != nil {
				return out, stack, err
			}
			emit(stmt)
			next = resume
		case "Tell":
			stmt, resume, isExpr, err := bh.tellStmt(pc, &stack)
			if err != nil {
				return out, stack, err
			}
			if isExpr {
				push(stmt) // (tell x to expr) used as a value
			} else {
				emit(stmt)
			}
			next = resume
		case "LinkRepeat":
			stmt, resume, err := bh.repeatStmt(pc)
			if err != nil {
				return out, stack, err
			}
			emit(stmt)
			next = resume
		case "ErrorHandler":
			stmt, resume, err := bh.tryStmt(pc)
			if err != nil {
				return out, stack, err
			}
			emit(stmt)
			next = resume
		case "Jump":
			// Structural jumps are consumed by the constructs above.
			return out, stack, errUnsupported{in, "stray jump"}
		default:
			return out, stack, errUnsupported{in, "not implemented"}
		}
		pc = next
	}
	return out, stack, nil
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
