package scpt

import (
	"slices"
	"strings"
)

// topLevelStmts finds top-level statements (not inside handler bodies).
func (dc *decompState) topLevelStmts(handlerBodyIDs map[nodeID]bool) []string {
	for _, id := range dc.nodeOrder {
		n := dc.nodes[id]
		if n.typ != nodeBlock || handlerBodyIDs[id] {
			continue
		}
		if len(n.children) == 0 || n.children[0] <= 0 {
			continue
		}
		lines := dc.block(id, 0)
		if len(lines) > 0 {
			return lines
		}
	}
	return nil
}

// handlerDef emits `on name(params) … end name`. The 'i' node is
// [signature, body]; the 'I' signature is [name, positional chain, given chain].
func (dc *decompState) handlerDef(id nodeID, depth int) []string {
	indent := strings.Repeat("\t", depth)
	n := dc.nodes[id]
	if len(n.children) < 2 {
		return []string{indent + "-- incomplete handler"}
	}
	sig, ok := dc.nodes[n.children[0]]
	if !ok || sig.typ != nodeCall || len(sig.children) == 0 {
		return []string{indent + "-- missing handler signature"}
	}
	name := dc.name(sig.children[0])
	kw := "on "
	if n.flags&flagThe != 0 {
		kw = "to " // `to doIt()` spelling
	}
	head := kw + name
	if dc.isBuiltin(sig.children[0]) {
		// Event handler (on run, on open x, on idle): command-style parameters.
		if args := dc.commandArgs(sig); args != "" {
			if sig.flags&flagAltSyntax != 0 {
				head += " of"
			}
			head += " " + args
		}
	} else if parts, ok := dc.interleaved(sig); ok {
		head = kw + parts
		name = dc.interleavedEnd(dc.refName[sig.children[0]])
	} else {
		head += dc.callArgs(sig, false)
	}
	lines := []string{dc.hdr(indent+head, n.children[1])}
	lines = append(lines, dc.body(n.children[1], depth+1)...)
	return append(lines, indent+"end "+name)
}

// block walks a 'k' node's statement linked list via paramMap.
// Each paramMap entry is a 2-element cons cell [head-stmt-id, tail-ref].
func (dc *decompState) block(kID nodeID, depth int) []string {
	kNode, ok := dc.nodes[kID]
	if !ok {
		return nil
	}
	if kNode.typ != nodeBlock {
		if kNode.typ == nodeLine && (kNode.flags&flagThe != 0 || dc.isContinuedExpr(kNode)) {
			// A lone expression as the whole body: `the (current date)'s time`.
			return []string{strings.Repeat("\t", depth) + dc.expr(kID)}
		}
		return dc.stmt(kID, depth)
	}

	var lines []string
	ref := child(kNode, 0)
	seen := make(map[nodeID]bool)
	for ref > 0 && !seen[ref] {
		seen[ref] = true
		entry, ok := dc.paramMap[ref]
		if !ok || len(entry) != 2 {
			break
		}
		if entry[0] > 0 {
			lines = append(lines, dc.stmt(entry[0], depth)...)
		}
		ref = entry[1]
	}
	return lines
}

// tellStmt renders 'O': [body, target]. A body that is a lone statement rather
// than a 'k' block came from the one-line `tell X to stmt` form.
func (dc *decompState) tellStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	if len(n.children) < 2 {
		return []string{indent + "-- tell (incomplete)"}
	}
	target := dc.tellTarget(n.children[1])
	if app := dc.appOf(n.children[1]); app != "" {
		dc.scopes = append(dc.scopes, app)
		defer func() { dc.scopes = dc.scopes[:len(dc.scopes)-1] }()
	}
	if n.flags&flagAltSyntax != 0 {
		dc.targetCall(n.children[0])
		brk := dc.stmtBreak(n.children[0])
		if brk {
			dc.contDepth++
		}
		inner := dc.brokenBody(n.children[0], brk)
		if brk {
			dc.contDepth--
		}
		if len(inner) == 1 {
			to := " to "
			if dc.stmtBreak(n.children[0]) {
				to = " to" + dc.contMark()
			}
			return []string{indent + "tell " + target + to + inner[0]}
		}
		// `tell a to tell b`, `tell a to repeat …`: a compound statement
		// follows `to` and carries the block.
		if bn, ok := dc.nodes[n.children[0]]; ok && bn.typ != nodeBlock {
			if brk { // `tell a to ¬` then the compound statement one level in
				return append([]string{indent + "tell " + target + " to ¬"}, dc.stmt(n.children[0], depth+1)...)
			}
			inner := dc.stmt(n.children[0], depth)
			if len(inner) > 0 {
				inner[0] = indent + "tell " + target + " to " + strings.TrimLeft(inner[0], "\t")
			}
			return inner
		}
	}
	lines := []string{dc.hdr(indent+"tell "+target, n.children[0])}
	lines = append(lines, dc.body(n.children[0], depth+1)...)
	return append(lines, indent+"end tell")
}

// tryStmt renders 'Q': [body, R (on error spec), handler body?].
func (dc *decompState) tryStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	lines := []string{dc.hdr(indent+"try", child(n, 0))}
	lines = append(lines, dc.body(child(n, 0), depth+1)...)
	handler := child(n, 2)
	if spec, ok := dc.nodes[child(n, 1)]; ok && spec.typ == nodeError {
		clause := dc.errorClause(spec)
		if handler != 0 || clause != "error" {
			lines = append(lines, dc.hdr(indent+"on "+clause, handler))
		}
	}
	lines = append(lines, dc.body(handler, depth+1)...)
	return append(lines, indent+"end try")
}

// errorClause renders an 'R' node, [error-keyword, message, labeled params],
// shared by the `error` command and the `on error` clause.
func (dc *decompState) errorClause(n nodeRec) string {
	const ev = "ascrerr "
	parts := []string{"error"}
	if msg := child(n, 1); msg != 0 {
		parts = append(parts, dc.loopParens(msg, dc.paramOperand(msg)))
	}
	for _, cell := range dc.cells(child(n, 2)) {
		label := dc.paramLabel(ev, cell[0])
		value := dc.paramOperand(cell[1])
		if dc.fromBytecode && (value == "number" || value == "partial result") {
			value = "(" + value + ")" // to (number): alone it would start the number parameter
		}
		parts = append(parts, label+" "+value)
	}
	return strings.Join(parts, " ")
}

// isStmtNode returns true for node types that can head a statement.
func isStmtNode(typ byte) bool {
	switch typ {
	case nodeLine, nodeSet, nodeCopy, nodeReturn, nodeIf, nodeTell, nodeTry, nodeRepeat, nodeRepeatTimes, nodeRepeatWhile, nodeRepeatUntil, nodeRepeatIn, nodeRepeatFrom, nodeExitRepeat, nodeCall, nodeBlock, nodeHandler, nodeProperty, nodeGlobal, nodeLocal, nodeUse, nodeConsider, nodeError, nodeTimeout, nodeTransaction, nodeUsingTerms, nodeScript:
		return true
	}
	return false
}

// maxNesting bounds rendering recursion; well-formed trees are shallow, but
// damaged files can contain reference cycles.
const maxNesting = 300

// stmt emits one or more lines for a statement node.
func (dc *decompState) stmt(id nodeID, depth int) []string {
	if dc.nesting > maxNesting || dc.activeStmt[id] {
		return []string{"-- (damaged file: cyclic statement)"}
	}
	if dc.activeStmt == nil {
		dc.activeStmt = map[nodeID]bool{}
	}
	dc.activeStmt[id] = true
	dc.nesting++
	defer func() { dc.nesting--; delete(dc.activeStmt, id) }()
	n, ok := dc.nodes[id]
	if !ok {
		return nil
	}
	switch n.typ {
	case nodeLine:
		return dc.lineStmt(id, n, depth)
	case nodeHandler:
		return dc.handlerDef(id, depth)
	case nodeProperty:
		return dc.propertyStmt(n, depth)
	case nodeGlobal: // global: [name chain]
		return indentedLine(depth, "global "+strings.Join(dc.argChain(child(n, 0)), ", "))
	case nodeUse:
		return dc.useStmt(n, depth)
	case nodeLocal: // local: [name chain]
		return indentedLine(depth, "local "+strings.Join(dc.argChain(child(n, 0)), ", "))
	case nodeError:
		return indentedLine(depth, dc.errorClause(n))
	case nodeTimeout:
		return dc.timeoutStmt(n, depth)
	case nodeUsingTerms:
		return dc.usingTermsStmt(n, depth)
	case nodeTransaction:
		return dc.transactionStmt(n, depth)
	case nodeScript:
		return dc.scriptStmt(n, depth)
	case nodeConsider:
		return dc.considerStmt(n, depth)
	case nodeSet:
		return dc.setStmt(n, depth)
	case nodeCopy:
		return dc.copyStmt(n, depth)
	case nodeReturn:
		return dc.returnStmt(n, depth)
	case nodeExitRepeat:
		return indentedLine(depth, "exit repeat")
	case nodeIf:
		return dc.ifStmt(n, depth)
	case nodeTell: // tell: [body, target]
		return dc.tellStmt(n, depth)
	case nodeTry:
		return dc.tryStmt(n, depth)
	case nodeRepeat, nodeRepeatTimes, nodeRepeatWhile, nodeRepeatUntil, nodeRepeatIn, nodeRepeatFrom:
		return dc.repeatStmt(n, depth)
	case nodeCall:
		dc.curCall = id
		return indentedLine(depth, dc.callExpr(n))
	case nodeBlock:
		return dc.block(id, depth)
	default:
		return indentedLine(depth, dc.stmtExpr(id))
	}
}

// indentedLine returns s as a single line indented to depth.
func indentedLine(depth int, s string) []string {
	return []string{strings.Repeat("\t", depth) + s}
}

// lineStmt prints a source line: [statement, comment, comment text]; empty means a blank line.
func (dc *decompState) lineStmt(id nodeID, n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	line := func(s string) []string { return []string{indent + s} }
	if cn, ok := dc.nodes[child(n, 0)]; ok && dc.isParenExpr(n) && (!isStmtNode(cn.typ) || cn.typ == nodeCall) {
		return line(dc.expr(id)) // a parenthesized expression statement
	}
	if dc.isContinuedExpr(n) {
		return line(dc.expr(id)) // an expression statement after `¬` breaks
	}
	var out []string
	if ch := child(n, 0); ch != 0 {
		if cn, ok := dc.nodes[ch]; ok && (!isStmtNode(cn.typ) || dc.isParenExpr(cn)) {
			out = line(dc.stmtExpr(ch))
		} else {
			out = dc.stmt(ch, depth)
		}
	}
	if c := dc.comment(n); c != "" && !dc.hoisted[id] {
		if len(out) == 0 {
			return line(c)
		}
		if strings.HasSuffix(out[len(out)-1], ":") {
			out[len(out)-1] += c // end foo:-- comment, as Script Editor prints it
		} else {
			out[len(out)-1] += " " + c
		}
	}
	if len(out) == 0 {
		if dc.hoisted[id] {
			return nil
		}
		return []string{indent} // Script Editor indents blank lines too
	}
	return out
}

// propertyStmt prints a property declaration: [name, initial value].
func (dc *decompState) propertyStmt(n nodeRec, depth int) []string {
	if len(n.children) < 2 {
		return indentedLine(depth, "-- property (incomplete)")
	}
	return indentedLine(depth, "property "+dc.name(n.children[0])+" : "+dc.expr(n.children[1]))
}

// useStmt prints a use statement: [name, target, labeled params].
func (dc *decompState) useStmt(n nodeRec, depth int) []string {
	var head strings.Builder
	head.WriteString("use ")
	if nm := child0(n); nm < 0 && dc.resolvable(nm) {
		head.WriteString(dc.name(nm) + " : ")
	}
	head.WriteString(dc.expr(child(n, 1)))
	for _, cell := range dc.cells(child(n, 2)) {
		label := useParams[dc.osCode[cell[0]]]
		if label == "" {
			label = dc.name(cell[0])
		}
		switch dc.boolLit(cell[1]) {
		case "true":
			head.WriteString(" with " + label)
		case "false":
			head.WriteString(" without " + label)
		default:
			head.WriteString(" " + label + " " + dc.operand(cell[1]))
		}
	}
	return indentedLine(depth, head.String())
}

// timeoutStmt prints a with timeout block: [body, seconds].
func (dc *decompState) timeoutStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	secs := dc.operand(child(n, 1))
	unit := " seconds"
	if secs == "1" {
		unit = " second"
	}
	out := []string{dc.hdr(indent+"with timeout of "+secs+unit, child(n, 0))}
	out = append(out, dc.body(child(n, 0), depth+1)...)
	return append(out, indent+"end timeout")
}

// usingTermsStmt prints a using terms from block: [body, application].
func (dc *decompState) usingTermsStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	out := []string{dc.hdr(indent+"using terms from "+dc.expr(child(n, 1)), child(n, 0))}
	if app := dc.appOf(child(n, 1)); app != "" {
		dc.scopes = append(dc.scopes, app)
		defer func() { dc.scopes = dc.scopes[:len(dc.scopes)-1] }()
	}
	out = append(out, dc.body(child(n, 0), depth+1)...)
	return append(out, indent+"end using terms from")
}

// transactionStmt prints a with transaction block: [body, session?].
func (dc *decompState) transactionStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	head := "with transaction"
	if sess := child(n, 1); sess != 0 {
		head += " " + dc.expr(sess)
	}
	out := []string{dc.hdr(indent+head, child(n, 0))}
	out = append(out, dc.body(child(n, 0), depth+1)...)
	return append(out, indent+"end transaction")
}

// scriptStmt prints a script object: [name, body].
func (dc *decompState) scriptStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	head := "script"
	if nm := child0(n); dc.resolvable(nm) {
		head += " " + dc.name(nm)
	}
	out := []string{dc.hdr(indent+head, child(n, 1))}
	if uses := dc.scriptUses(child(n, 1)); len(uses) > 0 {
		saved := dc.scopes
		dc.scopes = append(slices.Clone(dc.scopes), uses...)
		defer func() { dc.scopes = saved }()
	}
	out = append(out, dc.body(child(n, 1), depth+1)...)
	return append(out, indent+"end script")
}

// considerStmt prints a considering or ignoring block: [body, considered attrs, ignored attrs].
func (dc *decompState) considerStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	var head []string
	if c := dc.argChain(child(n, 1)); len(c) > 0 {
		head = append(head, "considering "+andList(c))
	}
	if ig := dc.argChain(child(n, 2)); len(ig) > 0 {
		if len(head) > 0 {
			head = append(head, "but ignoring "+andList(ig))
		} else {
			head = append(head, "ignoring "+andList(ig))
		}
	}
	if len(head) == 0 {
		head = []string{"considering"}
	}
	end := "end considering"
	if strings.HasPrefix(head[0], "ignoring") {
		end = "end ignoring"
	}
	out := []string{dc.hdr(indent+strings.Join(head, " "), child(n, 0))}
	out = append(out, dc.body(child(n, 0), depth+1)...)
	return append(out, indent+end)
}

// setStmt prints a set statement: [rhs, lhs].
func (dc *decompState) setStmt(n nodeRec, depth int) []string {
	if len(n.children) < 2 {
		return indentedLine(depth, "-- set (incomplete)")
	}
	value := dc.stmtExpr(n.children[0])
	if dc.fromBytecode && dc.joinsTo(value) {
		value = "(" + value + ")" // set x to (header of y), where to header is a term
	}
	if n.flags&flagAltSyntax != 0 && !dc.fromBytecode {
		// AppleScript 1.x's `make new x returning y`: set y to make new x.
		return indentedLine(depth, value+" returning "+dc.expr(n.children[1]))
	}
	return indentedLine(depth, "set "+dc.expr(n.children[1])+" to "+value)
}

// joinsTo reports whether "to " and the start of value spell a term in scope.
func (dc *decompState) joinsTo(value string) bool {
	for _, d := range dc.inScope() {
		if d == nil {
			continue
		}
		for _, m := range []map[string]string{d.enums, d.classes, d.props} {
			for _, name := range m {
				if rest, ok := strings.CutPrefix(name, "to "); ok && (value == rest || strings.HasPrefix(value, rest+" ")) {
					return true
				}
			}
		}
	}
	return false
}

// copyStmt prints a copy statement: [src, dst].
func (dc *decompState) copyStmt(n nodeRec, depth int) []string {
	if len(n.children) < 2 {
		return indentedLine(depth, "-- copy (incomplete)")
	}
	return indentedLine(depth, "copy "+dc.operand(n.children[0])+" to "+dc.expr(n.children[1]))
}

// emptyRef reports whether ref is an empty slot: a ref with no node, name,
// or value, which is how a line with no statement stores it, and how
// AppleScript 1.1 stores a return without a value.
func (dc *decompState) emptyRef(ref nodeID) bool {
	if n, ok := dc.nodes[ref]; ok && n.typ == nodeLiteral && len(n.children) == 1 {
		ref = n.children[0] // the literal that holds the slot
	}
	if ref >= 0 {
		return false
	}
	if _, ok := dc.nodes[ref]; ok {
		return false
	}
	_, isInt := dc.intByRef[ref]
	_, isEvent := dc.evCode[ref]
	_, isCode := dc.osCode[ref]
	return !isInt && !isEvent && !isCode && dc.refName[ref] == "" && dc.wrapType[ref] != wrapAppTerm
}

// returnStmt prints a return statement with an optional value.
func (dc *decompState) returnStmt(n nodeRec, depth int) []string {
	if ch := child(n, 0); ch != 0 && !dc.emptyRef(ch) {
		return indentedLine(depth, "return "+dc.stmtExpr(ch))
	}
	return indentedLine(depth, "return")
}

// stmtBreak reports whether statement wrapper id follows a `¬` break, as in
// `tell x to ¬` or `if c then ¬`.
func (dc *decompState) stmtBreak(id nodeID) bool {
	n, ok := dc.nodes[id]
	return ok && n.typ == nodeLine && n.flags&flagContinuation != 0
}

// brokenBody renders the statement after a one-line `tell … to` or `if …
// then`. After `to ¬` the body's own first break is already printed, so a
// body of more breaks starts at the next one.
func (dc *decompState) brokenBody(id nodeID, brk bool) []string {
	if n, ok := dc.nodes[id]; ok && brk && dc.isContinuedExpr(n) {
		return []string{dc.expr(child0(n))}
	}
	return dc.stmt(id, 0)
}

// isContinuedExpr reports whether statement 'l' node n, which has no comment,
// holds an expression that starts after `¬` line breaks.
func (dc *decompState) isContinuedExpr(n nodeRec) bool {
	c, ok := dc.nodes[child0(n)]
	return ok && n.flags&flagContinuation != 0 && c.typ == nodeLine && c.flags&flagContinuation != 0 && child(n, 1) <= 0
}

// comment returns the formatted source comment carried by 'l' node n.
func (dc *decompState) comment(n nodeRec) string {
	kind := n.flags & commentKindMask
	c, ok := dc.comments[child(n, 1)]
	if u, wrapped := dc.wrappedText(child(n, 2)); wrapped && child(n, 2) != 0 {
		c, ok = u, true // UTF-16 copy; the 0x0c text is Mac Roman
	}
	if !ok {
		if n.flags&flagContinuation != 0 {
			return "" // a continued statement, not a comment
		}
		switch {
		case kind == commentHash || kind == commentHeaderHash:
			return "#" // empty # comment
		case kind == commentLine || (kind == commentHeader && child(n, 0) != 0):
			return "--" // empty -- comment
		}
		return ""
	}
	c = strings.ReplaceAll(c, "\r", "\n") // CR LF is two line breaks, as Script Editor shows it
	switch kind {
	case commentHash, commentHeaderHash:
		return "#" + c
	case commentBlock, commentHeaderBlk:
		return "(*" + c + "*)"
	}
	return "--" + c
}

// hdr appends to a compound statement's header line the comment that the
// compiler attached to the first line of its body: a comment-only line, or
// one flagged as preceding its statement.
func (dc *decompState) hdr(header string, bodyID nodeID) string {
	first := bodyID
	if n, ok := dc.nodes[bodyID]; ok && n.typ == nodeBlock {
		cell, ok := dc.paramMap[child(n, 0)]
		if !ok || len(cell) != 2 {
			return header
		}
		first = cell[0]
	}
	n, ok := dc.nodes[first]
	if !ok || n.typ != nodeLine {
		return header
	}
	c := dc.comment(n)
	if k := n.flags & commentKindMask; c == "" || (k != commentHeader && k != commentHeaderBlk && k != commentHeaderHash) {
		return header
	}
	if dc.hoisted == nil {
		dc.hoisted = map[nodeID]bool{}
	}
	dc.hoisted[first] = true
	return header + " " + c
}

// body renders a statement or block child at the given depth.
func (dc *decompState) body(id nodeID, depth int) []string {
	if id <= 0 {
		return nil
	}
	return dc.block(id, depth)
}

// ifStmt renders 'Z': [cond, then, else-if chain, else]. The else-if chain is
// a cons list alternating condition and then-branch.
func (dc *decompState) ifStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	if len(n.children) < 2 {
		return []string{indent + "-- if (incomplete)"}
	}
	if n.flags&flagAltSyntax != 0 {
		brk := dc.stmtBreak(n.children[1])
		if brk {
			dc.contDepth++
		}
		body := dc.brokenBody(n.children[1], brk)
		if brk {
			dc.contDepth--
		}
		then := " then "
		if brk {
			then = " then" + dc.contMark()
		}
		if len(body) == 1 {
			return []string{indent + "if " + dc.stmtExpr(n.children[0]) + then + body[0]}
		}
		if bn, ok := dc.nodes[n.children[1]]; ok && bn.typ != nodeBlock && len(body) > 0 {
			// `if c then repeat …`: a compound statement follows `then`.
			if brk { // `if c then ¬` then the compound statement one level in
				return append([]string{indent + "if " + dc.stmtExpr(n.children[0]) + " then ¬"}, dc.stmt(n.children[1], depth+1)...)
			}
			body = dc.stmt(n.children[1], depth)
			body[0] = indent + "if " + dc.stmtExpr(n.children[0]) + then + strings.TrimLeft(body[0], "\t")
			return body
		}
	}
	lines := []string{dc.hdr(indent+"if "+dc.stmtExpr(n.children[0])+" then", n.children[1])}
	lines = append(lines, dc.body(n.children[1], depth+1)...)

	// Else-if chain.
	ref := child(n, 2)
	seen := make(map[nodeID]bool)
	for ref > 0 && !seen[ref] {
		seen[ref] = true
		condCell, ok := dc.paramMap[ref]
		if !ok || len(condCell) != 2 {
			break
		}
		thenCell, ok := dc.paramMap[condCell[1]]
		if !ok || len(thenCell) != 2 {
			break
		}
		lines = append(lines, dc.hdr(indent+"else if "+dc.stmtExpr(condCell[0])+" then", thenCell[0]))
		lines = append(lines, dc.body(thenCell[0], depth+1)...)
		ref = thenCell[1]
	}

	if els := child(n, 3); els != 0 {
		lines = append(lines, dc.hdr(indent+"else", els))
		lines = append(lines, dc.body(els, depth+1)...)
	}
	return append(lines, indent+"end if")
}

// repeatStmt renders every repeat form. Children always start with the body:
//
//	T [body]                      repeat
//	U [body, count]               repeat N times
//	V [body, cond]                repeat while
//	W [body, cond]                repeat until
//	X [body, var, list]           repeat with var in list
//	Y [body, var, from, to, by?]  repeat with var from … to … by …
func (dc *decompState) repeatStmt(n nodeRec, depth int) []string {
	indent := strings.Repeat("\t", depth)
	header := "repeat"
	if n.typ == nodeRepeatIn || n.typ == nodeRepeatFrom {
		dc.repeatWith++ // the loop's own line follows the rule too
		defer func() { dc.repeatWith-- }()
	}
	switch n.typ {
	case nodeRepeatTimes:
		header += " " + dc.stmtExpr(child(n, 1)) + " times"
	case nodeRepeatWhile:
		header += " while " + dc.stmtExpr(child(n, 1))
	case nodeRepeatUntil:
		header += " until " + dc.stmtExpr(child(n, 1))
	case nodeRepeatIn:
		if len(n.children) >= 3 {
			coll := dc.expr(n.children[2])
			if c, ok := dc.nodes[n.children[2]]; ok && (c.typ == nodeGet || c.typ == nodeWhose) {
				coll = "(" + coll + ")" // repeat with x in (get …), (every x whose …)
			} else {
				coll = dc.loopParens(n.children[2], coll)
			}
			header += " with " + dc.name(n.children[1]) + " in " + coll
		}
	case nodeRepeatFrom:
		if len(n.children) >= 4 {
			header += " with " + dc.name(n.children[1]) + " from " + dc.stmtExpr(n.children[2]) + " to " + dc.stmtExpr(n.children[3])
			if by := child(n, 4); by != 0 {
				header += " by " + dc.stmtExpr(by)
			}
		}
	}
	lines := []string{dc.hdr(indent+header, child(n, 0))}
	lines = append(lines, dc.body(child(n, 0), depth+1)...)
	return append(lines, indent+"end repeat")
}

// stmtExpr renders an expression that a statement consists of or assigns.
func (dc *decompState) stmtExpr(id nodeID) string {
	return dc.loopParens(id, dc.expr(id))
}

// loopParens adds the parentheses that Script Editor puts inside `repeat
// with` loops around an Objective-C style call or a whose filter that is a
// whole statement, value, condition or direct parameter.
func (dc *decompState) loopParens(id nodeID, s string) string {
	n, ok := dc.nodes[id]
	if !ok || dc.repeatWith == 0 {
		return s
	}
	if n.typ == nodeWhose || n.typ == nodeOf && n.flags&(flagPossessive|flagAltSyntax) != 0 && dc.isInterleavedCall(child0(n)) {
		return "(" + s + ")" // (x's foo:y), (items of x whose …)
	}
	return s
}

// tellTarget renders a tell block's target. Script Editor parenthesizes a
// whose filter, a command or an Objective-C style call there:
// tell (first process whose frontmost is true), tell (make new x).
func (dc *decompState) tellTarget(id nodeID) string {
	s := dc.expr(id)
	n, ok := dc.nodes[id]
	if !ok {
		return s
	}
	if n.typ == nodeWhose || dc.isCommand(id) || dc.isObjCCall(id) || dc.isLabeledCall(id) {
		return "(" + s + ")"
	}
	return s
}

// isObjCCall reports whether id is an Objective-C style call, alone or
// through a possessive: x's foo:y.
func (dc *decompState) isObjCCall(id nodeID) bool {
	n, ok := dc.nodes[id]
	for steps := 0; ok && n.typ == nodeOf && n.flags&flagPossessive != 0 && steps < 64; steps++ {
		n, ok = dc.nodes[child0(n)]
	}
	if !ok || n.typ != nodeCall {
		return false
	}
	_, objc := dc.interleaved(n)
	return objc
}
