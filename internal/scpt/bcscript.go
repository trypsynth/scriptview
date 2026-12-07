package scpt

import (
	"fmt"
	"slices"
	"strings"
)

// DecompileBytecode rebuilds source from bytecode alone. It is used for
// run-only scripts; for others it serves to validate the bytecode path.
func DecompileBytecode(f *File) (string, error) {
	dc := f.dc
	if dc == nil || dc.objects == nil {
		return "", fmt.Errorf("no bytecode")
	}
	root, ok := dc.value(0).(*fasBlock)
	if !ok || len(root.items) == 0 {
		return "", fmt.Errorf("no script object")
	}
	b := newBCBuilder(dc)
	table := root.items[len(root.items)-1]
	if root.kind == 16 || root.kind == 17 {
		// AppleScript 1.0 saves a run-only script that is only a run
		// handler as the handler itself, with no script object around it.
		table = []fasValue{nil, []fasValue{}, root}
	}
	var parent fasValue
	if root.kind == 15 && len(root.items) >= 3 {
		parent = root.items[2]
	}
	items, err := b.scriptItems(table, true, parent)
	if err != nil {
		return "", err
	}
	out := b.out
	out.wraps[0] = []nodeID{-1, b.node(nodeBlock, b.cons(items))}
	return decompileWith(out), nil
}

// scriptItems decompiles a script object's table
// [_, [names…], entries…] into top-level items.
// parent is the object's parent, which an explicit property parent names.
func (b *bcBuilder) scriptItems(v fasValue, top bool, parent fasValue) ([]nodeID, error) {
	saved := b.prior
	b.prior = map[string]bool{}
	for n := range saved {
		b.prior[n] = true
	}
	defer func() { b.prior = saved }()
	table, ok := v.([]fasValue)
	if ok && len(table) == 0 {
		return nil, nil // an empty script object
	}
	if !ok || len(table) < 2 {
		return nil, fmt.Errorf("malformed script table: %s", b.src.fasString(v)[:min(80, len(b.src.fasString(v)))])
	}
	names, _ := table[1].([]fasValue)
	scopeNames := make([]string, len(names))
	for i, n := range names {
		scopeNames[i] = b.src.fasString(n)
	}
	b.scopes = append(b.scopes, scopeNames)
	defer func() { b.scopes = b.scopes[:len(b.scopes)-1] }()
	var items, uses []nodeID
	var runBody []nodeID
	usePos := 0
	var afterUse []handlerCode
	written := map[string]bool{} // the script objects this scope defines
	// The compiler puts the implicit run handler after every other handler,
	// so a run handler anywhere else was written out: on run.
	lastHandler := -1
	for i, entry := range table[2:] {
		if e, ok := entry.(*fasBlock); ok && (e.kind == 16 || e.kind == 17) {
			lastHandler = i
		}
	}
	globalNames := map[string]bool{}
	if top {
		globalNames = b.globalAccesses(table[2:])
		// A name that a handler reaches as a property of the script is a
		// property, even when another handler declares it global.
		b.propGlobals = map[string]bool{}
		for n := range b.propertyAccesses(table[2:], scopeNames) {
			if globalNames[n] {
				delete(globalNames, n)
				b.propGlobals[n] = true
			}
		}
		b.declared = map[string]bool{}
		for _, g := range b.globals(table[2:]) {
			b.declared[strings.ToLower(b.out.refName[child0(b.out.nodes[g])])] = true
		}
	}
	for i, entry := range table[2:] {
		var name fasValue
		if i < len(names) {
			name = names[i]
		}
		if n, ok := name.(string); ok && isScript(entry) && !(top && globalNames[strings.ToLower(n)]) {
			b.prior[strings.ToLower(n)] = true
		}
		switch e := entry.(type) {
		case *fasBlock:
			switch e.kind {
			case 16, 17:
				h, ok := b.src.handlerFrom(e)
				if !ok {
					continue
				}
				if c, ok := h.name.(fasCode); ok && c.code == "aevtoapp" && top && len(h.params) == 0 && !h.hasPattern && i == lastHandler {
					// The implicit run handler: its body is the script's
					// top-level code.
					body, err := b.handlerBody(h, bodyRun)
					if err != nil {
						return nil, err
					}
					// A blank line or comment at the end of the body leaves a
					// StoreResult, GetResult tail, which only an explicit
					// on run … end run compiles to.
					// An empty body is an empty on run handler too: code
					// with no statements has no run handler.
					// A script object in the code was written in on run too: at
					// the top level it would be a property.
					// So is a global named like a term, which only a
					// declaration inside on run compiles to.
					if k := len(body); k > 0 && !b.isBlankLine(body[k-1]) && !definesScript(h) && !b.hasUsingTerms(body) && len(termGlobals(h)) == 0 {
						runBody = body
						continue
					}
				}
				if prev, ok := b.emittedScripts[e]; ok {
					// property sort : mergeSort, for a handler written above.
					items = append(items, b.node(nodeLine, b.node(nodeProperty, b.keyRef(name), b.node(nodeVar, b.keyRef(prev)))))
					continue
				}
				def, err := b.handlerDef(h, e, top)
				if err != nil {
					return nil, err
				}
				if b.emittedScripts == nil {
					b.emittedScripts = map[*fasBlock]fasValue{}
				}
				b.emittedScripts[e] = h.name
				items = append(items, def, b.node(nodeLine))
				continue
			case 15:
				if n, ok := name.(string); ok && top && globalNames[strings.ToLower(n)] {
					continue // a top-level variable's saved value: set BS to load script …
				}
				// A script object: {name, _, _, table}.
				if prev, ok := b.emittedScripts[e]; ok && len(e.items) >= 4 {
					// property suite : S, for a script S written above.
					items = append(items, b.node(nodeLine, b.node(nodeProperty, b.keyRef(name), b.node(nodeVar, b.keyRef(prev)))))
					continue
				}
				own, _ := e.items[0].(string)
				if n, ok := name.(string); ok && own != "" && !strings.EqualFold(n, own) && written[strings.ToLower(own)] {
					// property sub1 : sub_foo, a copy of a script written above.
					items = append(items, b.node(nodeLine, b.node(nodeProperty, b.keyRef(name), b.node(nodeVar, b.keyRef(own)))))
					continue
				}
				if len(e.items) >= 4 {
					written[strings.ToLower(own)] = true
					if b.emittedScripts == nil {
						b.emittedScripts = map[*fasBlock]fasValue{}
					}
					if e.items[0] != nil {
						b.emittedScripts[e] = e.items[0]
					}
					inner, err := b.scriptItems(e.items[3], false, e.items[2])
					if err != nil {
						return nil, err
					}
					objName := e.items[0]
					if objName == nil {
						// AppleScript 1.0 leaves a script object stored in
						// a property unnamed; the property names it.
						objName = name
					}
					obj := b.node(nodeScript, b.keyRef(objName), b.node(nodeBlock, b.cons(inner)))
					items = append(items, b.node(nodeLine, obj), b.node(nodeLine))
					continue
				}
			}
		}
		if c, ok := name.(fasCode); ok && c.code == "pimr" {
			uses = b.useStatements(entry)
			b.hidesAdditions = b.hidesAdditions || !top && !b.usesAdditions(uses)
			usePos = len(items)
			for _, later := range b.nestedEntries(table[2+i+1:]) {
				if h, ok := b.src.handlerFrom(later); ok {
					afterUse = append(afterUse, h)
				}
			}
			continue
		}
		if c, ok := name.(fasCode); ok && c.code == "pare" && entry == nil {
			// property parent : …, whose value is the object's parent.
			var value nodeID
			switch p := parent.(type) {
			case fasApp:
				value = b.literal(p)
			case *fasBlock:
				if p.kind == 15 && len(p.items) == 0 {
					value = b.node(nodeProp, b.termRef(fasCode{kind: osKindCode, code: "ascr"})) // AppleScript
				} else if p.kind == 20 && len(p.items) == 1 {
					// class "NSObject": a reference to the class of the
					// current application, which the source leaves out.
					value = b.literal(p.items[0])
					ref, _ := p.items[0].(*fasBlock)
					if n := b.out.nodes[value]; n.typ == nodeOf && len(n.children) == 2 && ref != nil && len(ref.items) > 0 {
						if c, ok := ref.items[0].(fasCode); ok && c.code == "cura" {
							value = n.children[0]
						}
					}
				}
			}
			if value != 0 {
				items = append(items, b.node(nodeLine, b.node(nodeProperty, b.keyRef(name), value)))
			}
			continue
		}
		// `use O : script "x"` stores O as a property referring to the
		// used script.
		if blk, ok := entry.(*fasBlock); ok && blk.kind == 20 && len(blk.items) == 1 && name != nil {
			if use, ok := b.useTargets[b.useKey(blk.items[0])]; ok {
				n := b.out.nodes[use]
				n.children[0] = b.keyRef(name)
				b.out.nodes[use] = n
				continue
			}
		}
		// A top-level variable's saved value, not a property.
		if n, ok := name.(string); ok && top && globalNames[strings.ToLower(n)] {
			continue
		}
		// Anything else is a property with its initial value.
		if name != nil {
			if n, ok := name.(string); ok {
				b.prior[strings.ToLower(n)] = true
			}
			prop := b.node(nodeProperty, b.keyRef(name), b.literal(entry))
			items = append(items, b.node(nodeLine, prop))
		}
	}
	// A use after other declarations stays there: its entry's place in
	// the name table sets the index of every name after it.
	if usePos > 0 && len(uses) > 0 && (b.usesAdditions(uses) || !b.callAdditions(afterUse)) {
		items = slices.Concat(items[:usePos], uses, []nodeID{b.node(nodeLine)}, items[usePos:])
		uses = nil
	}
	if n := len(items); !top && n > 0 && len(b.out.nodes[items[n-1]].children) == 0 {
		items = items[:n-1] // no blank line before `end script`
	}
	if top {
		if globals := b.globals(table[2:]); len(globals) > 0 {
			items = append([]nodeID{b.node(nodeLine, b.node(nodeGlobal, b.cons(globals)))}, items...)
		}
	}
	if top && len(runBody) > 0 && b.hidesAdditions && b.callsAdditions() {
		// A script object's use leaves out the scripting additions for the
		// code after it, so the top-level code that calls them came first.
		items = slices.Concat(runBody, []nodeID{b.node(nodeLine)}, items)
	} else if len(runBody) > 0 {
		items = append(items, runBody...)
	}
	if top && len(uses) == 0 && usePos == 0 {
		b.out.noUse = true
	}
	if len(uses) > 0 {
		if !b.usesAdditions(uses) && b.callsAdditions() {
			// Standard Additions commands compile only before a `use` that
			// leaves them out, so these came last.
			items = append(append(items, b.node(nodeLine)), uses...)
		} else {
			items = append(append(uses, b.node(nodeLine)), items...)
		}
	}
	return items, nil
}

// isScript reports whether a table entry is a script object.
func isScript(entry fasValue) bool {
	blk, ok := entry.(*fasBlock)
	return ok && blk.kind == 15
}

// hasUsingTerms reports whether stmts has a using terms from block. At the top
// level of a script it compiles to nothing, so its code was in on run.
func (b *bcBuilder) hasUsingTerms(stmts []nodeID) bool {
	return slices.ContainsFunc(stmts, func(s nodeID) bool {
		return b.out.nodes[child0(b.out.nodes[s])].typ == nodeUsingTerms
	})
}

// definesScript reports whether a handler's code stores a named script
// object in a local variable.
func definesScript(h handlerCode) bool {
	prog, _ := disassemble(h.code)
	for i := 1; i < len(prog); i++ {
		if prog[i-1].name == "EndDefineActor" && strings.HasPrefix(prog[i].name, "PopVariable") {
			return true
		}
	}
	return false
}

// usesAdditions reports whether use statements include `use scripting additions`.
func (b *bcBuilder) usesAdditions(uses []nodeID) bool {
	for _, u := range uses {
		x := b.out.nodes[child0(b.out.nodes[u])]
		if t, ok := b.out.nodes[child(x, 1)]; ok && t.typ == nodeEvery && b.out.osCode[child0(t)] == "osax" {
			return true
		}
	}
	return false
}

// coreAdditions holds the Standard Additions commands that AppleScript
// also defines, which compile after a use that leaves out the additions.
var coreAdditions = map[string]bool{
	"gtqpchlt": true, // choose from list
	"sysodela": true, // delay
	"sysonfo4": true, // info for
	"sysorpth": true, // path to resource
	"rdwrclos": true, // close access
	"sysodsct": true, // run script
	"GURLGURL": true, // open location
}

// callsAdditions reports whether the script calls a Standard Additions
// command that a use leaving out the additions would hide.
func (b *bcBuilder) callsAdditions() bool {
	return b.callAdditions(b.src.allHandlers())
}

func (b *bcBuilder) callAdditions(handlers []handlerCode) bool {
	for _, h := range handlers {
		for _, lit := range h.literals {
			if c, ok := lit.(fasCode); ok && c.kind == osKindEvent && b.src.dictSet()[""].events[c.code] != "" && !coreAdditions[c.code] {
				return true
			}
		}
	}
	return false
}

// globalAccesses returns the (lowercase) names that any handler reaches
// with PushGlobal or PopGlobal.
func (b *bcBuilder) globalAccesses(entries []fasValue) map[string]bool {
	out := map[string]bool{}
	for _, entry := range entries {
		h, ok := b.src.handlerFrom(entry)
		if !ok {
			continue
		}
		prog, _ := disassemble(h.code)
		for _, in := range prog {
			if strings.HasPrefix(in.name, "PushGlobal") || strings.HasPrefix(in.name, "PopGlobal") {
				if idx := in.args[len(in.args)-1]; idx >= 0 && idx < len(h.literals) {
					if name, ok := h.literals[idx].(string); ok {
						out[strings.ToLower(name)] = true
					}
				}
			}
		}
	}
	return out
}

// propertyAccesses returns the (lowercase) names that handlers reach as
// variables of the script whose table entries are given: its properties.
// A handler at the top reaches them one scope up, and a handler of a script
// object inside it one scope further for each handler and script object in
// between.
func (b *bcBuilder) propertyAccesses(entries []fasValue, names []string) map[string]bool {
	out := map[string]bool{}
	var walk func(entries []fasValue, level, depth int)
	walk = func(entries []fasValue, level, depth int) {
		if depth > 32 {
			return
		}
		for _, entry := range entries {
			if h, ok := b.src.handlerFrom(entry); ok {
				prog, _ := disassemble(h.code)
				for _, in := range prog {
					if (in.name == "PushParentVariable" || in.name == "PopParentVariable") && in.args[0] == level && in.args[1] >= 0 && in.args[1] < len(names) {
						out[strings.ToLower(names[in.args[1]])] = true
					}
				}
				walk(h.literals, level+1, depth+1)
				continue
			}
			if e, ok := entry.(*fasBlock); ok && e.kind == 15 && len(e.items) >= 4 {
				if table, ok := e.items[3].([]fasValue); ok && len(table) > 2 {
					walk(table[2:], level+1, depth+1)
				}
			}
		}
	}
	walk(entries, 1, 0)
	return out
}

// globals returns the variables that handlers reach as globals, which the
// source must have declared (`global x`): top-level code sees its variables
// as globals without one, but a handler only with a declaration.
func (b *bcBuilder) globals(entries []fasValue) []nodeID {
	seen := map[string]bool{"result": true, "applescript": true}
	topLevel := map[*fasBlock]bool{}
	for _, entry := range entries {
		if blk, ok := entry.(*fasBlock); ok {
			topLevel[blk] = true
		}
	}
	var out []nodeID
	for _, entry := range b.nestedEntries(entries) {
		h, ok := b.src.handlerFrom(entry)
		if !ok {
			continue
		}
		blk, _ := entry.(*fasBlock)
		if c, ok := h.name.(fasCode); ok && c.code == "aevtoapp" && topLevel[blk] {
			continue // the script's own run handler: its variables are globals anyway
		}
		prog, _ := disassemble(h.code)
		for _, in := range prog {
			if !strings.HasPrefix(in.name, "PushGlobal") && !strings.HasPrefix(in.name, "PopGlobal") {
				continue
			}
			idx := in.args[len(in.args)-1]
			if idx < 0 || idx >= len(h.literals) {
				continue
			}
			name, ok := h.literals[idx].(string)
			if !ok || seen[strings.ToLower(name)] || b.propGlobals[strings.ToLower(name)] {
				continue
			}
			seen[strings.ToLower(name)] = true
			out = append(out, b.node(nodeVar, b.nameRef(name)))
		}
	}
	return out
}

// nestedEntries returns entries and the entries of the script objects
// among them or in their handlers, at any depth: a script object's handler
// sees the globals that the top level declares.
func (b *bcBuilder) nestedEntries(entries []fasValue) []fasValue {
	out := slices.Clone(entries)
	for _, entry := range entries {
		if h, ok := b.src.handlerFrom(entry); ok {
			out = append(out, b.nestedEntries(h.literals)...)
			continue
		}
		e, ok := entry.(*fasBlock)
		if !ok || e.kind != 15 || len(e.items) < 4 {
			continue
		}
		if table, ok := e.items[3].([]fasValue); ok && len(table) > 2 {
			out = append(out, b.nestedEntries(table[2:])...)
		}
	}
	return out
}

// handlerBody decompiles a handler's code into statements.
// Handler kinds for handlerBody: which variables a local declaration names.
const (
	bodyInit = iota // a script object's own code: its variables are properties
	bodyHandler
	bodyRun // a run handler: its undeclared variables are global
)

func (b *bcBuilder) handlerBody(h handlerCode, kind int) ([]nodeID, error) {
	prog, err := disassemble(h.code)
	if err != nil {
		return nil, err
	}
	bh := &bcHandler{b: b, h: h, prog: prog, index: map[int]int{}}
	for i, in := range prog {
		bh.index[in.off] = i
	}
	bh.index[len(h.code)] = len(prog)
	stmts, err := bh.stmts(0, len(h.code))
	if n := len(prog); err == nil && n >= 3 && prog[n-1].name == "Return" && bh.blankTail(n-1) {
		// A blank line (or comment) after the last statement compiles to
		// this tail instead of a bare Return.
		stmts = append(stmts, b.node(nodeLine))
	}
	if err == nil && kind != bodyInit {
		if decl := bh.localDecl(kind == bodyRun); decl != 0 {
			stmts = append([]nodeID{decl}, stmts...)
		}
		terms := termGlobals(h)
		var names []nodeID
		for _, c := range terms {
			names = append(names, b.literal(c))
		}
		for _, n := range b.propGlobalsIn(h) {
			names = append(names, b.node(nodeVar, b.nameRef(n)))
		}
		if len(names) > 0 {
			stmts = append([]nodeID{b.node(nodeLine, b.node(nodeGlobal, b.cons(names)))}, stmts...)
		}
	}
	return stmts, err
}

// propGlobalsIn returns the properties that h reaches as globals, which it
// must declare global.
func (b *bcBuilder) propGlobalsIn(h handlerCode) []string {
	if len(b.propGlobals) == 0 {
		return nil
	}
	prog, _ := disassemble(h.code)
	var out []string
	seen := map[string]bool{}
	for _, in := range prog {
		if !strings.HasPrefix(in.name, "PushGlobal") && !strings.HasPrefix(in.name, "PopGlobal") {
			continue
		}
		if idx := in.args[len(in.args)-1]; idx >= 0 && idx < len(h.literals) {
			if n, ok := h.literals[idx].(string); ok && b.propGlobals[strings.ToLower(n)] && !seen[strings.ToLower(n)] {
				seen[strings.ToLower(n)] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// globalTerm reports whether code names a term outside any tell block.
func globalTerm(code string) bool {
	for _, d := range []*dict{coreDict, terms.dicts[""], terms.dicts["AppleScript"], builtinDict} {
		if d.lookup(code, kindValue) != "" {
			return true
		}
	}
	return false
}

// predefinedGlobals are the codes of AppleScript's own variables, such as
// result and days, which every handler reaches as globals undeclared.
var predefinedGlobals = map[string]bool{
	"ascr": true, "rslt": true, "days": true, "quot": true, "pi  ": true, "spac": true,
	"tab ": true, "ret ": true, "lnfd": true, "week": true, "hour": true, "min ": true,
}

// termGlobals returns the globals of h that are named like a term, such as
// selection. global selection inside a handler stores the term's code as the
// variable's name; nothing else compiles to that, and only inside the
// handler: at the top level, selection is the term.
func termGlobals(h handlerCode) []fasCode {
	prog, _ := disassemble(h.code)
	var out []fasCode
	seen := map[string]bool{}
	for _, in := range prog {
		if !strings.HasPrefix(in.name, "PushGlobal") && !strings.HasPrefix(in.name, "PopGlobal") {
			continue
		}
		if idx := in.args[len(in.args)-1]; idx >= 0 && idx < len(h.literals) {
			if c, ok := h.literals[idx].(fasCode); ok && !seen[c.code] && !predefinedGlobals[c.code] {
				seen[c.code] = true
				out = append(out, c)
			}
		}
	}
	return out
}

// localDecl rebuilds the local declaration that the order of the handler's
// variables implies. The compiler numbers variables in the order its code
// first uses them, so a variable numbered out of that order, or never used,
// was declared: local a, b. In the implicit run handler, a variable is local
// only when declared, or as a loop or error variable.
func (bh *bcHandler) localDecl(run bool) nodeID {
	vars := bh.h.vars
	np := paramVarCount(bh.h.params) + len(bh.h.pattern) + bh.h.labeled // on open {a, b}: the pattern's names
	if len(vars) <= np {
		return 0
	}
	index := map[string]int{}
	for i, v := range vars {
		if _, ok := index[strings.ToLower(v)]; !ok {
			index[strings.ToLower(v)] = i
		}
	}
	seen := map[int]bool{}
	auto := map[int]bool{} // loop and error variables
	var order []int
	use := func(i int, implicit bool) {
		if i < np || i >= len(vars) || seen[i] {
			return
		}
		seen[i] = true
		order = append(order, i)
		if implicit {
			auto[i] = true
		}
	}
	byName := func(v fasValue, implicit bool) {
		if name, ok := v.(string); ok {
			if i, ok := index[strings.ToLower(name)]; ok {
				use(i, implicit)
			}
		}
	}
	for _, in := range bh.prog {
		switch in.name {
		case "PushVariable", "PopVariable", "PushVariableExtended", "PopVariableExtended":
			use(in.args[len(in.args)-1], false)
		case "EndDefineActor":
			// script x … end script defines x, local without a declaration.
			if i := bh.index[in.off+in.size]; i < len(bh.prog) {
				if next := bh.prog[i]; next.name == "PopVariable" || next.name == "PopVariableExtended" {
					use(next.args[len(next.args)-1], true)
				}
			}
		case "RepeatInRange", "RepeatInCollection":
			if len(in.args) > 0 {
				use(in.args[0], true)
			}
		case "HandleError":
			if len(in.args) >= 1 {
				byName(bh.lit(in.args[0]), true)
			}
			if len(in.args) >= 2 {
				if bind, ok := bh.lit(in.args[1]).(fasBinding); ok {
					for _, v := range bind.values {
						byName(v, true)
					}
				}
			}
		}
	}
	// Declare vars[np..k] for the smallest k after which the remaining
	// variables appear in use order, and every variable that must be
	// declared is covered.
	outer := func(name string) bool {
		name = strings.ToLower(name)
		if bh.b.declared[name] {
			return true
		}
		return bh.b.prior[name]
	}
	k := np - 1
	for i := np; i < len(vars); i++ {
		// A variable that shares its name with a global or an earlier
		// property was declared, or it would be that one. Loop and error
		// variables are local anyway, and so is every variable of the run
		// handler that the table lists. A variable named like a term, such
		// as password, is one only when declared; an app's term only inside
		// its tell block, where this declaration can't go.
		c, term := bh.h.varTerms[i]
		term = term && globalTerm(c.code)
		if !seen[i] || run && !auto[i] || !run && !auto[i] && outer(vars[i]) || term {
			k = i
		}
	}
	for ; k < len(vars)-1; k++ {
		next := k + 1
		ok := true
		for _, i := range order {
			if i <= k {
				continue
			}
			if i != next {
				ok = false
				break
			}
			next++
		}
		if ok && next == len(vars) {
			break
		}
	}
	if k < np {
		return 0
	}
	var names []nodeID
	for i := np; i <= k; i++ {
		names = append(names, bh.varRef(i))
	}
	return bh.b.node(nodeLine, bh.b.node(nodeLocal, bh.b.cons(names)))
}

// handlerDef builds an 'i' handler definition node.
func (b *bcBuilder) handlerDef(h handlerCode, blk *fasBlock, top bool) (nodeID, error) {
	kind := bodyHandler
	if c, ok := h.name.(fasCode); ok && c.code == "aevtoapp" && top {
		kind = bodyRun
	}
	stmts, err := b.handlerBody(h, kind)
	if err != nil {
		return 0, err
	}
	body := b.node(nodeBlock, b.cons(stmts))
	var params []nodeID
	for _, p := range h.params {
		if name, ok := p.(string); ok {
			params = append(params, b.node(nodeVar, b.nameRef(name)))
		} else {
			params = append(params, b.literal(p))
		}
	}
	nameRef := b.keyRef(h.name)
	var sig nodeID
	if _, event := h.name.(fasCode); event {
		// Event handler: `on open theFiles` — the direct parameter first.
		direct := b.ref()
		if len(params) > 0 {
			direct = params[0]
		}
		if h.hasPattern {
			var names []nodeID
			for _, p := range h.pattern {
				names = append(names, b.node(nodeVar, b.nameRef(p)))
			}
			direct = b.node(nodeList, b.cons(names))
		}
		sig = b.node(nodeCall, nameRef, direct, b.labeledParams(blk))
	} else {
		plist := b.ref()
		if h.direct && len(params) == 1 {
			plist = params[0] // on mk of x by y
		} else if len(params) > 0 {
			plist = b.cons(params)
		}
		sig = b.node(nodeCall, nameRef, plist, b.labeledParams(blk))
	}
	return b.node(nodeHandler, sig, body), nil
}

// labeledParams builds the given/preposition cells from a handler block's
// labeled-parameter binding (label → variable name).
func (b *bcBuilder) labeledParams(blk *fasBlock) nodeID {
	bind, ok := blk.items[3].(fasBinding)
	if !ok || len(bind.keys) == 0 {
		return b.ref()
	}
	var keys, values []nodeID
	for i := range bind.keys {
		keys = append(keys, b.keyRef(bind.keys[i]))
		if name, ok := bind.values[i].(string); ok {
			values = append(values, b.node(nodeVar, b.nameRef(name)))
		} else {
			values = append(values, b.literal(bind.values[i]))
		}
	}
	return b.cells(keys, values)
}

// parentName resolves a variable of an enclosing script object: level 1 is
// the script defining the current handler.
func (bh *bcHandler) parentName(level, index int) string {
	if level >= 1 && level <= len(bh.b.scopes) {
		names := bh.b.scopes[len(bh.b.scopes)-level]
		if index >= 0 && index < len(names) {
			return names[index]
		}
	}
	return fmt.Sprintf("parent%d_%d", level, index)
}

// specBlock builds a precompiled reference literal. Block kinds mirror the
// MakeObjectAlias forms offset by 21: 20 a reference to, 21 property,
// 22 every, 23 some, 24 index, 25 key, 27 range, 30 beginning, 31 end,
// 32 middle. Items start with the container (nil for none).
func (b *bcBuilder) specBlock(x *fasBlock) (nodeID, bool) {
	it := x.items
	withContainer := func(part nodeID) nodeID {
		if len(it) == 0 || it[0] == nil {
			if x.kind == 21 && b.out.nodes[part].typ == nodeVar {
				// A variable of the script: a reference to my NSWorkspace's
				// sharedWorkspace. Without my, a name that isn't a
				// variable, such as a class of the bridge, doesn't compile.
				return b.node(nodeOf, part, b.node(nodeMe))
			}
			return part
		}
		container := it[0]
		if c, ok := container.(*fasBlock); ok && (c.kind == 15 || c.kind == 19 && len(c.items) == 0) {
			return part // the script itself (use scripting additions), or the item a whose test checks
		}
		if c, ok := container.(*fasBlock); ok && c.kind == 20 && len(c.items) == 1 {
			container = c.items[0] // only the outermost reference says "a reference to"
		}
		return b.node(nodeOf, part, b.literal(container))
	}
	key := func(v fasValue) nodeID { return b.keyRef(v) }
	switch {
	case x.kind == 20 && len(it) == 1:
		return b.node(nodeRefTo, b.literal(it[0])), true
	case x.kind == 21 && len(it) == 2:
		part := b.node(nodeProp, key(it[1]))
		if _, ident := it[1].(string); ident {
			part = b.node(nodeVar, key(it[1]))
		}
		if c, ok := it[0].(fasCode); ok && c.code == "cura" {
			id := b.node(nodeOf, part, b.literal(it[0]))
			b.out.nodes[id] = nodeRec{typ: nodeOf, flags: flagPossessive, children: b.out.nodes[id].children}
			return id, true
		}
		return withContainer(part), true
	case x.kind == 22 && len(it) == 2:
		return withContainer(b.node(nodeEvery, key(it[1]))), true
	case x.kind == 23 && len(it) == 2:
		return withContainer(b.node(nodeSome, key(it[1]))), true
	case x.kind == 24 && len(it) == 3:
		return withContainer(b.node(nodeIndex, key(it[1]), b.literal(it[2]))), true
	case x.kind == 25 && len(it) >= 3:
		form := fasValue(fasCode{kind: osKindCode, code: "name"})
		if len(it) >= 4 {
			form = it[3]
		}
		return withContainer(b.node(nodeKey, key(it[1]), b.literal(it[2]), key(form))), true
	case x.kind == 27 && len(it) == 4:
		n := b.node(nodeRange, key(it[1]), b.literal(it[2]), b.literal(it[3]))
		b.out.nodes[n] = nodeRec{typ: nodeRange, flags: flagThe, children: b.out.nodes[n].children}
		return withContainer(n), true
	case x.kind == 26 && len(it) == 2:
		container := it[0]
		if c, ok := container.(*fasBlock); ok && c.kind == 20 && len(c.items) == 1 {
			container = c.items[0]
		}
		return b.node(nodeWhose, b.literal(container), b.literal(it[1])), true
	case x.kind >= 33 && x.kind <= 43 && len(it) == 2:
		// A whose test: 33 plus the MakeComp kind.
		ops := []byte{binaryNodeType["Equal"], binaryNodeType["NotEqual"], binaryNodeType["GreaterThan"],
			binaryNodeType["GreaterThanOrEqual"], binaryNodeType["LessThan"], binaryNodeType["LessThanOrEqual"],
			binaryNodeType["StartsWith"], binaryNodeType["EndsWith"], binaryNodeType["Contains"], nodeAnd, nodeOr}
		return b.node(ops[x.kind-33], b.literal(it[0]), b.literal(it[1])), true
	case x.kind == 44 && len(it) == 1:
		return b.node(nodeNot, b.literal(it[0])), true
	case x.kind == 30 && len(it) == 1:
		return withContainer(b.node(nodeBeginning)), true
	case x.kind == 31 && len(it) == 1:
		return withContainer(b.node(nodeEnd)), true
	case x.kind == 32 && len(it) == 1:
		return withContainer(b.node(nodeMiddle)), true
	case x.kind == 123 && len(it) == 3:
		// An optional/typed handler parameter: name [as class] [: default].
		name := key(it[0])
		if s := b.out.refName[name]; strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
			if b.out.verbatim == nil {
				b.out.verbatim = map[nodeID]bool{}
			}
			b.out.verbatim[name] = true // a pattern, kept as text: given t:{hours:h} : {hours:0}
		}
		v := b.node(nodeVar, name)
		if it[1] != nil {
			v = b.node(nodeCoerce, v, b.literal(it[1]))
		}
		if it[2] != nil {
			return b.node(nodeOptionalParam, v, b.literal(it[2])), true
		}
		return v, true
	}
	return 0, false
}

// useKey identifies a use target regardless of its container, which is the
// script itself in the use statement and absent in the named property.
func (b *bcBuilder) useKey(v fasValue) string {
	if blk, ok := v.(*fasBlock); ok && len(blk.items) > 0 {
		return fmt.Sprintf("%d:%s", blk.kind, b.src.fasString(blk.items[1:]))
	}
	return b.src.fasString(v)
}

// useStatements builds `use …` statements from the required-imports
// property: block4{count, block0{records…}}.
func (b *bcBuilder) useStatements(v fasValue) []nodeID {
	outer, ok := v.(*fasBlock)
	if !ok || len(outer.items) < 2 {
		return nil
	}
	inner, ok := outer.items[1].(*fasBlock)
	if !ok {
		return nil
	}
	var out []nodeID
	for _, rec := range inner.items {
		bind, ok := rec.(fasBinding)
		if !ok {
			continue
		}
		var target nodeID
		var targetValue fasValue
		var keys, values []nodeID
		for i, k := range bind.keys {
			kc, _ := k.(fasCode)
			switch {
			case kc.code == "cobj" || b.src.fasString(k) == "item":
				val := bind.values[i]
				if blk, ok := val.(*fasBlock); ok && blk.kind == 20 && len(blk.items) == 1 {
					val = blk.items[0] // the reference, not `a reference to`
				}
				target, targetValue = b.literal(val), val
				if t := b.out.nodes[target]; t.typ == nodeEvery {
					t.flags = flagAltSyntax // use scripting additions (plural)
					b.out.nodes[target] = t
				}
			case kc.code == "vers" || b.src.fasString(k) == "version":
				keys = append(keys, b.termRef(fasCode{kind: osKindCode, code: "minv"}))
				values = append(values, b.literal(bind.values[i]))
			}
		}
		if target == 0 {
			target = b.node(nodeProp, b.termRef(fasCode{kind: osKindCode, code: "ascr"}))
		}
		labels := b.ref()
		if len(keys) > 0 {
			labels = b.cells(keys, values)
		}
		use := b.node(nodeUse, b.ref(), target, labels)
		if b.useTargets == nil {
			b.useTargets = map[string]nodeID{}
		}
		b.useTargets[b.useKey(targetValue)] = use
		out = append(out, b.node(nodeLine, use))
	}
	return out
}

// scriptInit decompiles a script object's init handler into its body:
// assignments to the object's own variables become properties.
func (b *bcBuilder) scriptInit(blk *fasBlock) ([]nodeID, error) {
	h, ok := b.src.handlerFrom(blk)
	if !ok {
		return nil, fmt.Errorf("malformed script init")
	}
	own := map[string]bool{}
	for _, v := range h.vars {
		own[v] = true
	}
	stmts, err := b.handlerBody(h, bodyInit)
	if err != nil {
		return nil, err
	}
	var props, rest []nodeID
	for _, st := range stmts {
		n := b.out.nodes[child0(b.out.nodes[st])]
		if n.typ == nodeSet && len(n.children) == 2 {
			if t := b.out.nodes[n.children[1]]; t.typ == nodeVar && own[b.out.refName[child0(t)]] {
				if b.out.osCode[child0(t)] == "pimr" {
					// use framework "X" inside the script object.
					if uses := b.usesFromNode(n.children[0]); len(uses) > 0 {
						b.hidesAdditions = b.hidesAdditions || !b.usesAdditions(uses)
						props = append(props, uses...)
						continue
					}
				}
				props = append(props, b.node(nodeLine, b.node(nodeProperty, child0(t), n.children[0])))
				continue
			}
		}
		if n.typ == nodeProperty { // property parent : …, in declaration order
			props = append(props, st)
			continue
		}
		rest = append(rest, st)
	}
	return append(props, rest...), nil
}

// isBlankLine reports whether stmt is an empty line node.
func (b *bcBuilder) isBlankLine(stmt nodeID) bool {
	n, ok := b.out.nodes[stmt]
	return ok && n.typ == nodeLine && len(n.children) == 0
}

// paramVarCount counts the variables a handler's parameters name: one for
// each name, including those in a pattern such as {a, b}.
func paramVarCount(params []fasValue) int {
	n := 0
	for _, p := range params {
		if list, ok := p.([]fasValue); ok {
			n += paramVarCount(list)
		} else if blk, ok := p.(*fasBlock); ok && blk.kind == 0 {
			n += paramVarCount(blk.items)
		} else if ok && blk.kind == 4 && len(blk.items) >= 2 {
			n += paramVarCount(blk.items[1:]) // {count, names}
		} else {
			n++
		}
	}
	return n
}

// usesFromNode turns the value a script object's init handler gives its
// required import items, {{item:a reference to framework "X"}, …}, into use
// statements.
func (b *bcBuilder) usesFromNode(list nodeID) []nodeID {
	l := b.out.nodes[list]
	if l.typ == nodeConcat && len(l.children) == 2 && b.out.osCode[child0(b.out.nodes[l.children[0]])] == "pimr" {
		// A later use: required import items & {{item:…}}.
		return b.usesFromNode(l.children[1])
	}
	if l.typ != nodeList {
		return nil
	}
	var out []nodeID
	for ref, steps := child0(l), 0; ref > 0 && steps < 1000; steps++ {
		cell, ok := b.out.paramMap[ref]
		if !ok || len(cell) != 2 {
			break
		}
		rec := b.out.nodes[cell[0]]
		if rec.typ != nodeRecord {
			return nil
		}
		var target nodeID
		var keys, values []nodeID
		for _, c := range b.out.cells(child0(rec)) {
			switch code := b.out.osCode[c[0]]; {
			case code == "cobj" || b.out.refName[c[0]] == "item":
				target = c[1]
				if t := b.out.nodes[target]; t.typ == nodeRefTo {
					target = child0(t) // the reference, not a reference to
				}
			case code == "vers" || b.out.refName[c[0]] == "version":
				keys = append(keys, b.termRef(fasCode{kind: osKindCode, code: "minv"}))
				values = append(values, c[1])
			default:
				return nil
			}
		}
		if target == 0 {
			return nil
		}
		labels := b.ref()
		if len(keys) > 0 {
			labels = b.cells(keys, values)
		}
		out = append(out, b.node(nodeLine, b.node(nodeUse, b.ref(), target, labels)))
		ref = cell[1]
	}
	return out
}
