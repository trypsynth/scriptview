package scpt

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// stmt emits one or more lines for a statement node.
func (dc *decompState) litExpr(n nodeRec) string {
	if len(n.children) == 0 {
		return "<lit>"
	}
	ch := n.children[0]
	if w := dc.wraps[ch]; dc.wrapType[ch] == wrapSpecifier && len(w) == 2 && n.end-n.start == 1 && dc.osCode[w[0]] == "cura" {
		// Old compilers stored a bare `version` as a precompiled
		// `version of current application`; the source had one word.
		return dc.name(w[1])
	}
	return dc.litRef(ch)
}

// litRef resolves the payload ref of a literal: a negative ref names an
// integer or term; a positive one points at a text, real, date, or app record.
func (dc *decompState) litRef(ch nodeID) string {
	if o, ok := dc.objects[ch]; ok && o.typ == objList && len(o.refs) == 0 {
		return "{}" // an empty list cell, as AppleScript 1.0 stored {}
	}
	if ch < 0 {
		if v, ok := dc.intByRef[ch]; ok {
			return fmt.Sprintf("%d", v)
		}
		if dc.resolvable(ch) {
			return dc.nameAs(ch, kindValue)
		}
		return fmt.Sprintf("<ref%d>", ch)
	}
	if d, ok := dc.descByID[ch]; ok {
		return descLiteral(d)
	}
	if v, ok := dc.realByID[ch]; ok {
		if dc.fromBytecode {
			return formatReal(v)
		}
		return formatRealRounded(v)
	}
	if app, ok := dc.appByID[ch]; ok {
		return "application " + quoteAS(dc.displayAppName(app))
	}
	if txt, ok := dc.comments[ch]; ok {
		return quoteAS(txt) // pre-Unicode string literal (0x0c, Mac Roman)
	}
	if dc.wrapType[ch] == wrapAppTerm {
		return dc.nameAs(ch, kindValue)
	}
	if w := dc.wraps[ch]; dc.wrapType[ch] == wrapOptional && len(w) >= 5 {
		// Optional handler parameter: `x as integer : 0`.
		return dc.expr(w[2]) + " : " + dc.expr(w[4])
	}
	if dc.wrapType[ch] == wrapSpecifier {
		// Precompiled object specifier: [container, property/class code].
		w := dc.wraps[ch]
		if len(w) == 2 {
			container := dc.litRef(w[0])
			if app, ok := dc.appByID[w[0]]; ok {
				// Specifiers resolve their application by name, never ".app".
				container = "application " + quoteAS(strings.TrimSuffix(app, ".app"))
			}
			return dc.name(w[1]) + " of " + container
		}
	}
	if txt, ok := dc.wrappedText(ch); ok {
		return quoteAS(txt)
	}
	if dc.wrapType[ch] == wrapObject {
		if s, ok := dc.objectRef(ch); ok {
			return s
		}
	}
	if w := dc.wraps[ch]; dc.wrapType[ch] == wrapList && len(w) == 2 && dc.wrapType[w[1]] == wrapItems && dc.helperDepth <= maxNesting {
		// A precompiled list: [count, items].
		items0, ok := dc.wraps[w[1]]
		if !ok {
			return fmt.Sprintf("<lit%d>", ch)
		}
		dc.helperDepth++
		defer func() { dc.helperDepth-- }()
		var items []string
		for _, it := range items0 {
			items = append(items, dc.litRef(it))
		}
		return "{" + strings.Join(items, ", ") + "}"
	}
	return fmt.Sprintf("<lit%d>", ch)
}

// objectRef prints a precompiled object reference, as a recorded script
// stores the objects of the commands it recorded: file "Read Me" of
// folder "Docs" of startup disk. The chain ends at the application the
// command went to, which is left out, as Script Editor leaves it out.
func (dc *decompState) objectRef(ref nodeID) (string, bool) {
	if dc.helperDepth > maxNesting {
		return "", false // damaged file: cyclic references
	}
	dc.helperDepth++
	defer func() { dc.helperDepth-- }()
	w := dc.wraps[ref]
	of := func(container nodeID) (string, bool) {
		if _, ok := dc.appByID[container]; ok {
			return "", true
		}
		s, ok := dc.objectRef(container)
		return " of " + s, ok
	}
	switch dc.wrapType[ref] {
	case wrapObject: // [reference]
		if len(w) == 1 {
			return dc.objectRef(w[0])
		}
	case wrapSpecifier: // [container, property]
		if len(w) == 2 {
			rest, ok := of(w[0])
			return dc.name(w[1]) + rest, ok
		}
	case wrapEvery: // [container, class]
		if len(w) == 2 {
			rest, ok := of(w[0])
			return "every " + dc.className(w[1]) + rest, ok
		}
	case wrapNamed: // [container, class, name or index]
		if len(w) == 3 {
			rest, ok := of(w[0])
			return dc.className(w[1]) + " " + dc.litRef(w[2]) + rest, ok
		}
	}
	return "", false
}

// callExpr renders an 'I' call node: [name, args, labeled params].
// Builtin (event) commands take a direct parameter and keyword parameters;
// user handlers take a positional list and/or `given label:value` pairs.
func (dc *decompState) callExpr(n nodeRec) string {
	if len(n.children) == 0 {
		return "<call>"
	}
	if w := dc.wraps[n.children[0]]; dc.wrapType[n.children[0]] == wrapAppTerm && len(w) == 2 {
		// A command from a specific application's dictionary.
		if app := dc.appOf(w[1]); app != "" {
			dc.scopes = append(dc.scopes, app)
			defer func() { dc.scopes = dc.scopes[:len(dc.scopes)-1] }()
		}
		n.children = append([]nodeID{w[0]}, n.children[1:]...)
	}
	name := dc.name(n.children[0])
	if !dc.isBuiltin(n.children[0]) {
		if dc.targeted[dc.curCall] {
			if parts, ok := dc.interleaved(n); ok {
				return parts
			}
		}
		return name + dc.callArgs(n, true)
	}

	saved := dc.cmdLabels
	dc.cmdLabels = map[string]bool{}
	for _, d := range dc.inScope() {
		for label := range d.eventLabels(dc.evCode[n.children[0]]) {
			dc.cmdLabels[label] = true
		}
	}
	defer func() { dc.cmdLabels = saved }()
	if args := dc.commandArgs(n); args != "" {
		if n.flags&flagAltSyntax != 0 {
			if n.flags&flagIsForm == flagIsForm {
				// Postfix form: x exists, x count, end run. Keyword
				// parameters follow the name: x «event …» given ….
				direct, rest := dc.commandParts(n)
				if direct != "" && rest != "" {
					return direct + " " + name + " " + rest
				}
				return args + " " + name
			}
			return name + " of " + args // `count of x`, `set eof of f to 0`
		}
		return name + " " + args
	}
	return name
}

// commandArgs renders a command's direct parameter and keyword parameters.
func (dc *decompState) commandArgs(n nodeRec) string {
	direct, rest := dc.commandParts(n)
	if direct == "" {
		return rest
	}
	if rest == "" {
		return direct
	}
	return direct + " " + rest
}

// tightCommands holds the Standard Additions commands whose direct
// parameter takes only an operand: ASCII character 65 + n adds n to the
// character, where do shell script "x" & y joins the text first.
var tightCommands = map[string]bool{
	"sysontoc": true, // ASCII character
	"sysocton": true, // ASCII number
	"rdwrgeof": true, // get eof
}

// commandParts renders a command's direct parameter and, separately, its
// keyword parameters.
func (dc *decompState) commandParts(n nodeRec) (string, string) {
	ev := dc.evCode[child0(n)]
	var parts []string
	directPart := ""
	if direct := child(n, 1); direct != 0 {
		if dn, ok := dc.nodes[direct]; ok {
			arg := dc.operand(direct)
			if dn.typ == nodeWhose || dn.typ == nodeCoerce && dc.cmdLabels["as"] && (macOS < 27 || dc.fromBytecode) || dc.fromBytecode && binOps[dn.typ].tok != "" && (dc.mentionsLabel(direct, 0) || tightCommands[ev]) {
				// click (first item whose …); do shell script (x as string),
				// where `as string` would be the command's own parameter;
				// do shell script ("x" & password), where password would be;
				// ASCII character (65 + n). osadecompile on macOS 27 leaves
				// out the parentheses around x as string.
				arg = "(" + arg + ")"
			} else {
				arg = dc.loopParens(direct, arg)
			}
			directPart = arg
		} else if args := dc.argChain(direct); len(args) > 0 {
			directPart = strings.Join(args, ", ")
		}
	}
	var given, with, without []string
	cells := dc.cells(child(n, 2))
	hasOf := false
	cmdParts := map[int]string{} // part index → its parameter label
	// A value under given prints last anyway: only values in place count.
	lastValue, inOrder := dc.flagOrder(cells, func(cell []nodeID) bool {
		_, user := dc.refName[cell[0]]
		return user || strings.HasPrefix(dc.paramLabel(ev, cell[0]), "«")
	})
	for _, cell := range cells {
		hasOf = hasOf || dc.paramLabel(ev, cell[0]) == "of"
	}
	for i, cell := range cells {
		label := dc.paramLabel(ev, cell[0])
		if _, user := dc.refName[cell[0]]; user && dc.boolLit(cell[1]) == "" {
			// A user-defined label on a command handler: `given label:value`.
			given = append(given, dc.name(cell[0])+":"+dc.operand(cell[1]))
			continue
		}
		raw := strings.HasPrefix(label, "«")
		if raw {
			// No terminology for this parameter: name the label code as a
			// term when possible (string:, with number).
			if code, ok := dc.osCode[cell[0]]; ok {
				if name := dc.anyTerm4(code); name != "" {
					label = name
				}
			}
		}
		if raw && (dc.boolLit(cell[1]) == "" || dc.fromBytecode && len(given) > 0) {
			given = append(given, label+":"+dc.paramOperand(cell[1]))
			continue
		}
		switch lit := dc.boolLit(cell[1]); {
		case dc.fromBytecode && (i < lastValue || !inOrder) && lit != "":
			parts = append(parts, label+" "+lit) // hidden answer false
		case lit == "true":
			with = append(with, label)
		case lit == "false":
			without = append(without, label)
		default:
			value := dc.expr(cell[1])
			n := dc.nodes[cell[1]]
			switch {
			case hasOf && dc.isBareOfRef(cell[1]) || dc.isBareOfRef(cell[1]) && strings.HasPrefix(value, label+" "):
				value = "(" + value + ")" // offset of x in (item 1 of y), output volume (output volume of s)
			case n.typ == nodeGet || dc.fromBytecode && (n.typ == nodeCoerce && dc.cmdLabels["as"] || dc.isLabeledCall(cell[1])):
				// default items (get item 1 of x), message (m as text) as
				// critical, on (f for x)
				value = "(" + value + ")"
			case dc.isCommand(cell[1]) && dc.hasArgs(cell[1]):
				cmdParts[len(parts)] = label
			}
			parts = append(parts, label+" "+value)
		}
	}
	// Boolean parameters merge: `with a and b without c`.
	if len(with) > 0 {
		parts = append(parts, "with "+andList(with))
	}
	if len(without) > 0 {
		parts = append(parts, "without "+andList(without))
	}
	if len(given) > 0 {
		parts = append(parts, "given "+strings.Join(given, ", "))
	}
	for i, label := range cmdParts {
		if i < len(parts)-1 { // default location (path to …) without invisibles
			parts[i] = label + " (" + strings.TrimPrefix(parts[i], label+" ") + ")"
		}
	}
	return directPart, strings.Join(parts, " ")
}

// isIntLiteral reports whether id is an integer literal.
func (dc *decompState) isIntLiteral(id nodeID) bool {
	n, ok := dc.nodes[id]
	if !ok || n.typ != nodeLiteral {
		return false
	}
	_, isInt := dc.intByRef[child0(n)]
	return isInt
}

// hasArgs reports whether command node id takes any arguments, which would
// run on into the parameters that follow it.
func (dc *decompState) hasArgs(id nodeID) bool {
	n := dc.nodes[id]
	if n.typ == nodeGet {
		return true
	}
	return child(n, 1) > 0 || child(n, 2) > 0
}

// isTargetedCall reports whether id is a handler call, which binds to the
// nearest `'s` target.
func (dc *decompState) isTargetedCall(id nodeID) bool {
	n, ok := dc.nodes[dc.unwrap(id)]
	return ok && n.typ == nodeCall && !dc.isBuiltin(child0(n))
}

// isBareOfRef reports whether id is `x of y`, or a coercion of one, with no
// parentheses: inside `offset of … in …` its `of` would bind to the command.
func (dc *decompState) isBareOfRef(id nodeID) bool {
	v, ok := dc.nodes[id]
	if ok && v.typ == nodeCoerce {
		v, ok = dc.nodes[child0(v)]
	}
	return ok && v.typ == nodeOf && v.flags&flagPossessive == 0 && !dc.isMyCall(id)
}

// interleaved renders an Objective-C style handler name such as
// "foo_bar_" with arguments (a, b) as "foo:a bar:b", as Script Editor does
// whenever the name's segments line up with the positional arguments.
func (dc *decompState) interleaved(n nodeRec) (string, bool) {
	if dc.noUse {
		// Without a use statement, foo:x bar:y doesn't compile, so the
		// script wrote foo_bar_(x, y).
		return "", false
	}
	raw := dc.refName[child0(n)]
	if !strings.HasSuffix(raw, "_") || child(n, 2) != 0 {
		return "", false
	}
	segs := selectorSegs(raw)
	var args []nodeID
	ref := child(n, 1)
	for steps := 0; ref > 0 && steps < 1000; steps++ {
		cell, ok := dc.paramMap[ref]
		if !ok || len(cell) != 2 {
			break
		}
		args = append(args, cell[0])
		ref = cell[1]
	}
	if segs == nil || len(segs) != len(args) {
		return "", false
	}
	parts := make([]string, len(segs))
	for i, seg := range segs {
		arg := dc.expr(args[i])
		if an, ok := dc.nodes[args[i]]; ok {
			switch an.typ {
			case nodeLiteral:
				if code, term := dc.osCode[child0(an)]; term && dc.boolLit(args[i]) == "" && code != "yes " && code != "no  " && !strings.HasPrefix(arg, "«") {
					arg = "(" + arg + ")" // constants: (missing value), (null), but not «constant …»
				}
			case nodeProp:
				if strings.Contains(arg, " ") && !strings.HasPrefix(arg, "«") {
					arg = "(" + arg + ")"
				}
			case nodeOf, nodeIndex, nodeKey, nodeEvery, nodeWhose, nodeRange, nodeCoerce, nodeNot: // references, coercions, not
				arg = "(" + arg + ")"
			case nodeCall:
				if dc.isCommand(args[i]) {
					arg = "(" + arg + ")" // x's addObject:(do shell script "…")
				}
			default:
				if op, ok := binOps[an.typ]; ok && op.prec <= 7 { // + - and weaker
					arg = "(" + arg + ")"
				}
			}
		}
		parts[i] = dc.quoteSeg(seg) + ":" + arg
	}
	return strings.Join(parts, " "), true
}

// quoteSeg renders one segment of an interleaved handler name, piping it
// when it is reserved or spells a term.
func (dc *decompState) quoteSeg(seg string) string {
	if c, ok := dc.canonical[strings.ToLower(seg)]; ok {
		seg = c
	}
	if dc.isTermWord(seg) && isValidIdent(seg) {
		return pipe(seg)
	}
	return quoteIdent(seg)
}

// interleavedEnd renders the `end` line name for an interleaved handler.
func (dc *decompState) interleavedEnd(raw string) string {
	segs := selectorSegs(raw)
	for i, seg := range segs {
		segs[i] = dc.quoteSeg(seg) + ":"
	}
	return strings.Join(segs, "")
}

// selectorSegs splits a handler name such as foo_bar_ into the parts of
// foo:x bar:y. Leading underscores belong to the first part: _notify_ is
// _notify:x. It returns nil for a name with an empty part, such as __ or
// foo__, which only the foo_(x) form can spell.
func selectorSegs(raw string) []string {
	name := strings.TrimLeft(raw, "_")
	segs := strings.Split(strings.TrimSuffix(name, "_"), "_")
	if slices.Contains(segs, "") {
		return nil
	}
	segs[0] = raw[:len(raw)-len(name)] + segs[0]
	return segs
}

// reservedWords are AppleScript keywords that must be written |quoted| when
// used as identifiers.
var reservedWords = func() map[string]bool {
	m := map[string]bool{}
	for w := range strings.FieldsSeq(`about above after against and app application around as at back
		before beginning behind below beneath beside between but by considering contain contains
		continue copy div does eighth else end equal equals error every exit false fifth first for
		fourth from front get given global if ignoring in into is it its last local me middle mod my
		ninth not of on onto or over prop property put ref reference repeat return returning script
		second set seventh since sixth some tell tenth that the then third through thru timeout
		times to transaction true try until where while whose with without`) {
		m[w] = true
	}
	return m
}()

// quoteIdent wraps name in |bars| when it is not a plain identifier.
func quoteIdent(name string) string {
	if reservedWords[strings.ToLower(name)] || !isValidIdent(name) || (name[0] >= '0' && name[0] <= '9') {
		return pipe(name)
	}
	return name
}

// pipeEscapes are the characters Script Editor escapes inside |bars|.
var pipeEscapes = strings.NewReplacer(`\`, `\\`, `|`, `\|`, "\t", `\t`, "\n", `\n`, "\r", `\r`)

// pipe wraps name in |bars|, escaping backslashes, bars and control
// characters: |\\n|, |\||, |a\tb|.
func pipe(name string) string {
	return "|" + pipeEscapes.Replace(name) + "|"
}

// callArgs renders a user handler's argument list, from either a call or a
// signature: "(a, b)", " given k:v", or both.
// flagOrder returns the index of the last parameter that isn't true or
// false, and whether the flags after it run every true before every false.
// Run-only output must keep the parameter order, and with moves a label to
// the end, with before without.
func (dc *decompState) flagOrder(cells [][]nodeID, skip func([]nodeID) bool) (lastValue int, inOrder bool) {
	lastValue, inOrder = -1, true
	for i, cell := range cells {
		if dc.boolLit(cell[1]) == "" && (skip == nil || !skip(cell)) {
			lastValue = i
		}
	}
	seenFalse := false
	for _, cell := range cells[lastValue+1:] {
		lit := dc.boolLit(cell[1])
		inOrder = inOrder && !(seenFalse && lit == "true")
		seenFalse = seenFalse || lit == "false"
	}
	return lastValue, inOrder
}

// givenOrder reports whether a handler call's labeled parameters run true
// flags, then false flags, then values: the order that with, without and
// given put them in.
func (dc *decompState) givenOrder(cells [][]nodeID) bool {
	rank := map[string]int{"true": 0, "false": 1, "": 2}
	last := 0
	for _, cell := range cells {
		if _, ok := prepositions[dc.osCode[cell[0]]]; ok {
			continue
		}
		r := rank[dc.boolLit(cell[1])]
		if r < last {
			return false
		}
		last = r
	}
	return true
}

func (dc *decompState) callArgs(n nodeRec, isCall bool) string {
	var args []string
	direct := ""
	if a := child(n, 1); a != 0 {
		if _, ok := dc.nodes[a]; ok {
			direct = " of " + dc.operand(a) // `on doIt of x` labeled direct parameter
		} else {
			args = dc.argChain(a)
		}
	}
	var given, withs, withouts []string
	cells := dc.cells(child(n, 2))
	lastValue, inOrder := dc.flagOrder(cells, nil)
	givenOrder := dc.givenOrder(cells)
	for i, cell := range cells {
		if prep, ok := prepositions[dc.osCode[cell[0]]]; ok {
			switch lit := dc.boolLit(cell[1]); {
			case dc.fromBytecode && (i < lastValue || !inOrder):
			case lit == "true":
				withs = append(withs, prep) // f to true prints as f with to
				continue
			case lit == "false":
				withouts = append(withouts, prep)
				continue
			}
			value := dc.expr(cell[1])
			if dc.isCommand(cell[1]) && dc.hasArgs(cell[1]) {
				value = "(" + value + ")" // on (path to desktop), but on current date
			}
			direct += " " + prep + " " + value
			continue
		}
		switch lit := dc.boolLit(cell[1]); {
		case dc.fromBytecode && !givenOrder:
			given = append(given, dc.name(cell[0])+":"+dc.operand(cell[1])) // given a:false, c:3
		case lit == "true":
			withs = append(withs, dc.name(cell[0]))
		case lit == "false":
			withouts = append(withouts, dc.name(cell[0]))
		default:
			given = append(given, dc.name(cell[0])+":"+dc.operand(cell[1]))
		}
	}
	out := direct
	if direct == "" && (len(args) > 0 || len(given)+len(withs)+len(withouts) == 0) {
		out = "(" + strings.Join(args, ", ") + ")"
	}
	if len(withs) > 0 {
		out += " with " + andList(withs)
	}
	if len(withouts) > 0 {
		out += " without " + andList(withouts)
	}
	if len(given) > 0 {
		out += " given " + strings.Join(given, ", ")
	}
	return out
}

// cells walks a chain of 3-slot [key, value, next] cells (records, labeled
// parameters) and returns each cell.
func (dc *decompState) cells(ref nodeID) [][]nodeID {
	var out [][]nodeID
	seen := make(map[nodeID]bool)
	for ref > 0 && !seen[ref] {
		seen[ref] = true
		cell, ok := dc.paramMap[ref]
		if !ok || len(cell) != 3 {
			break
		}
		out = append(out, cell)
		ref = cell[2]
	}
	return out
}

// boolLit returns "true"/"false" if id is a boolean literal, else "".
func (dc *decompState) boolLit(id nodeID) string {
	n, ok := dc.nodes[id]
	if !ok || n.typ != nodeLiteral || len(n.children) == 0 {
		return ""
	}
	switch dc.osCode[n.children[0]] {
	case "true":
		return "true"
	case "fals":
		return "false"
	}
	return ""
}

// prepositions are the labels AppleScript allows for user handler
// parameters, keyed by code: `on rangeSum from a to b`.
var prepositions = map[string]string{
	"abou": "about", "abve": "above", "agst": "against", "aprt": "apart from",
	"arnd": "around", "asdf": "aside from", "at  ": "at", "belw": "below",
	"bnth": "beneath", "bsid": "beside", "btwn": "between", "by  ": "by",
	"for ": "for", "from": "from", "isto": "instead of", "into": "into",
	"of  ": "of", "on  ": "on", "onto": "onto", "outo": "out of", "over": "over",
	"snce": "since", "thru": "thru", "undr": "under", "to  ": "to", "in  ": "in",
}

// useParams names the labeled parameters of `use` statements.
var useParams = map[string]string{"minv": "version", "impt": "importing"}

// numericOrdinal renders 1 as "1st", 2 as "2nd", 11 as "11th", …
func numericOrdinal(v int) string {
	suffix := "th"
	if v%100 < 11 || v%100 > 13 {
		switch v % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(v) + suffix
}

// andList joins items as "a, b and c".
func andList(items []string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// isCommand reports whether id is a builtin command invocation, which needs
// parentheses when nested inside another expression.
func (dc *decompState) isCommand(id nodeID) bool {
	n, ok := dc.nodes[id]
	if ok && n.typ == nodeGet {
		return true
	}
	return ok && n.typ == nodeCall && len(n.children) > 0 && dc.isBuiltin(n.children[0])
}

// operand renders id as an expression, parenthesizing builtin commands.
func (dc *decompState) operand(id nodeID) string {
	if dc.isCommand(id) {
		return "(" + dc.expr(id) + ")"
	}
	return dc.expr(id)
}

// paramOperand renders a parameter's value like operand, except that a raw
// «event …» with no parameters of its own stays bare: given «class x»:«event y».
func (dc *decompState) paramOperand(id nodeID) string {
	s := dc.expr(id)
	if dc.isCommand(id) && !(dc.nodes[id].typ == nodeCall && !dc.hasArgs(id) && strings.HasPrefix(s, "«event ")) {
		return "(" + s + ")"
	}
	return s
}

// joinItems renders a cons chain as a comma-separated list, keeping `¬`
// breaks the source placed before a comma.
func (dc *decompState) joinItems(ref nodeID) string {
	var sb strings.Builder
	seen := make(map[nodeID]bool)
	for i := 0; ref > 0 && !seen[ref]; i++ {
		seen[ref] = true
		cell, ok := dc.paramMap[ref]
		if !ok || len(cell) != 2 {
			break
		}
		if i > 0 {
			sb.WriteString(", ")
		}
		if cell[0] > 0 {
			sb.WriteString(dc.listItem(cell[0], cell[1]))
		} else if dc.resolvable(cell[0]) {
			sb.WriteString(dc.name(cell[0]))
		}
		ref = cell[1]
	}
	return sb.String()
}

// listItem renders an item of a list or argument list, with the rest of the
// chain after it: {(f with a), b}, where with a, b would be two flags.
func (dc *decompState) listItem(id, rest nodeID) string {
	item := dc.expr(id)
	if dc.fromBytecode && rest > 0 && dc.hasFlags(id) {
		return "(" + item + ")"
	}
	return item
}

// hasFlags reports whether id is a call with a true or false parameter.
func (dc *decompState) hasFlags(id nodeID) bool {
	return (dc.isCommand(id) || dc.isLabeledCall(id)) && slices.ContainsFunc(dc.cells(child(dc.nodes[id], 2)), func(cell []nodeID) bool {
		return dc.boolLit(cell[1]) != ""
	})
}

// argChain walks a paramMap linked list collecting argument expressions.
func (dc *decompState) argChain(ref nodeID) []string {
	var args []string
	seen := make(map[nodeID]bool)
	for ref > 0 && !seen[ref] {
		seen[ref] = true
		entry, ok := dc.paramMap[ref]
		if !ok || len(entry) != 2 {
			break
		}
		headID, tail := entry[0], entry[1]
		if headID > 0 {
			if a := dc.listItem(headID, tail); a != "" {
				args = append(args, a)
			}
		} else if headID < 0 {
			if dc.resolvable(headID) {
				args = append(args, dc.name(headID))
			}
		}
		if tail <= 0 {
			break
		}
		ref = tail
	}
	return args
}

// binOp describes an infix operator node: its source spelling and binding
// precedence (higher binds tighter), used to decide where parentheses go.
type binOp struct {
	tok  string
	prec int
}

// binOps maps FASD node types to infix operators. Arithmetic and comparison
// opcodes are allocated sequentially by the compiler.
var binOps = map[byte]binOp{
	nodePow:        {"^", 9},
	nodeMul:        {"*", 8},
	nodeDiv:        {"/", 8},
	nodeIntDiv:     {"div", 8},
	nodeMod:        {"mod", 8},
	nodeAdd:        {"+", 7},
	nodeSub:        {"-", 7},
	nodeConcat:     {"&", 6},
	nodeLT:         {"<", 4},
	nodeLE:         {"≤", 4},
	nodeGT:         {">", 4},
	nodeGE:         {"≥", 4},
	nodeStartsWith: {"starts with", 4},
	nodeEndsWith:   {"ends with", 4},
	nodeContains:   {"contains", 4},
	nodeEq:         {"=", 3},
	nodeNE:         {"≠", 3},
	nodeAnd:        {"and", 1},
	nodeOr:         {"or", 0},
}

// opSynonyms maps (operator node type, header flags) to the English spelling
// the source used, e.g. "is" or "comes before" instead of a symbol.
var opSynonyms = map[byte]map[uint16]string{
	nodeEq:         {flagIsForm: "is", flagAltSyntax: "is equal to"},
	nodeNE:         {flagThe: "is not", flagAltSyntax: "is not equal to"},
	nodeLT:         {flagAltSyntax: "is less than", flagComesForm: "comes before", flagThe: "is not greater than or equal to"},
	nodeGT:         {flagAltSyntax: "is greater than", flagComesForm: "comes after", flagThe: "is not less than or equal to"},
	nodeLE:         {flagAltSyntax: "is less than or equal to", flagThe: "is not greater than", flagComesForm: "does not come after"},
	nodeGE:         {flagAltSyntax: "is greater than or equal to", flagThe: "is not less than", flagComesForm: "does not come before"},
	nodeStartsWith: {flagThe: "begins with"},
}

// ordinals names the element indexes AppleScript prints as words.
var ordinals = map[int]string{
	1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth",
	6: "sixth", 7: "seventh", 8: "eighth", 9: "ninth", 10: "tenth", -1: "last",
}

// plural returns the plural form of a class name, as used by "windows" or
// "text items".
func plural(name string) string {
	switch {
	case strings.HasSuffix(strings.ToLower(name), "text"), strings.HasPrefix(name, "«"):
		return name
	case strings.HasSuffix(name, "s"), strings.HasSuffix(name, "x"),
		strings.HasSuffix(name, "ch"), strings.HasSuffix(name, "sh"):
		return name + "es"
	case strings.HasSuffix(name, "y") && !strings.ContainsAny(name[len(name)-2:len(name)-1], "aeiou"):
		return name[:len(name)-1] + "ies"
	}
	return name + "s"
}

const (
	precAs   = 5
	precNot  = 2
	precAtom = 10
)

// expr returns an inline expression string (no indent, no newline).
func (dc *decompState) expr(id nodeID) string {
	if dc.nesting > maxNesting || dc.active[id] {
		return "«…»" // damaged file: cyclic references
	}
	if dc.active == nil {
		dc.active = map[nodeID]bool{}
	}
	dc.active[id] = true
	dc.nesting++
	defer func() { dc.nesting--; delete(dc.active, id) }()
	n, ok := dc.nodes[id]
	if !ok {
		return dc.litRef(id)
	}
	if op, ok := binOps[n.typ]; ok {
		return dc.binaryExpr(n, op)
	}
	switch n.typ {
	case nodeVar: // variable reference
		if len(n.children) == 0 {
			return "<var>"
		}
		return dc.name(n.children[0])
	case nodeLiteral:
		return dc.litExpr(n)
	case nodeCall:
		dc.curCall = id
		return dc.callExpr(n)
	case nodeLine: // source-level wrapper: parentheses and/or the article "the"
		return dc.lineExpr(n)
	case nodeNot: // not — folded into "does not contain", "is not in", …
		return dc.notExpr(n)
	case nodeNegate: // unary minus
		return dc.negateExpr(n)
	case nodeCoerce: // coercion: [value, class]
		return dc.coerceExpr(n)
	case nodeOf: // property/element "of": [part, container]
		return dc.ofExpr(id, n)
	case nodeSet: // assignment in expression context — its value
		return dc.expr(child(n, 0))
	case nodeProp: // property or class name
		if len(n.children) == 0 {
			return "<ref>"
		}
		name := dc.name(n.children[0])
		if code := dc.osCode[n.children[0]]; dc.fromBytecode && prepositions[code] == name {
			return "«class " + rawCode(code) + "»" // «class from» of x: from alone is a keyword
		}
		return name
	case nodeEvery: // every <class>
		return dc.everyExpr(n)
	case nodeSome: // some <class>
		return "some " + dc.className(child0(n))
	case nodeMiddle: // middle <class>
		return "middle " + dc.className(child0(n))
	case nodeIndex: // <class> <index>
		return dc.indexExpr(n)
	case nodeRange: // <class> <from> thru <to>
		return dc.rangeExpr(n)
	case nodeEnd:
		if n.flags&flagThe != 0 {
			return "back" // make new … at back
		}
		return "end"
	case nodeMe:
		return "me"
	case nodeTell: // bytecode decompiler: a tell used as a value
		return "(tell " + dc.expr(child(n, 1)) + " to " + dc.expr(child(n, 0)) + ")"
	case nodeOptionalParam: // bytecode decompiler: optional parameter `x as class : default`
		return dc.expr(child(n, 0)) + " : " + dc.expr(child(n, 1))
	case nodeIt:
		return "it"
	case nodeContinue: // continue: pass a call to the parent script
		dc.targetCall(child(n, 0)) // continue initWithFrame:frame
		return "continue " + dc.expr(child(n, 0))
	case nodeGet: // get
		return "get " + dc.expr(child(n, 0))
	case nodeBeginning:
		if n.flags&flagThe != 0 {
			return "front" // make new … at front
		}
		return "beginning"
	case nodeKey: // <class> id <value>
		return dc.keyExpr(n)
	case nodeRefTo:
		if c, ok := dc.nodes[child(n, 0)]; ok && c.typ == nodeWhose {
			return "a reference to (" + dc.expr(child(n, 0)) + ")" // a reference to (first item whose …)
		}
		return "a reference to " + dc.expr(child(n, 0))
	case nodeWhose: // filter: every X whose condition
		return dc.whoseExpr(n)
	case nodeList: // list literal: children[0] is a cons chain
		return "{" + dc.joinItems(child(n, 0)) + "}"
	case nodeLinkedList: // list literal written with brackets
		return "[" + dc.joinItems(child(n, 0)) + "]"
	case nodeRecord: // record literal: children[0] is a chain of [key, value, next] cells
		return dc.recordExpr(n)
	default:
		return fmt.Sprintf("<%c%d>", n.typ, id)
	}
}

// binaryExpr renders a binary operator such as x + y or a contains b.
func (dc *decompState) binaryExpr(n nodeRec, op binOp) string {
	if len(n.children) < 2 {
		return "<" + op.tok + ">"
	}
	if n.typ == nodeContains && n.flags&flagAltSyntax != 0 {
		container := dc.sub(n.children[0], op.prec+1)
		if dc.isMyCall(n.children[0]) {
			container = dc.expr(n.children[0]) // x is in my list
		}
		item := dc.sub(n.children[1], op.prec)
		if dc.isMyCall(n.children[1]) {
			item = dc.expr(n.children[1]) // my f(x) is in L
		}
		return item + " is in " + container
	}
	if (n.typ == nodeEq || n.typ == nodeNE) && n.flags == flagPossessive {
		// `x is running` compiles to `running of x = true`.
		if p, ok := dc.nodes[n.children[0]]; ok && p.typ == nodeOf && len(p.children) == 2 {
			verb := " is "
			if n.typ == nodeNE {
				verb = " is not "
			}
			return dc.expr(p.children[1]) + verb + dc.expr(p.children[0])
		}
	}
	if alt, ok := opSynonyms[n.typ][n.flags]; ok {
		op.tok = alt
	}
	// Script Editor parenthesizes `my f()` only as the right operand of
	// arithmetic.
	left, right := dc.sub(n.children[0], op.prec), dc.sub(n.children[1], op.prec+1)
	if n.typ == nodePow { // ^ groups to the right: (x ^ 2) ^ 0.5, x ^ 2 ^ 0.5
		left, right = dc.sub(n.children[0], op.prec+1), dc.sub(n.children[1], op.prec)
	}
	if l, ok := binOps[dc.nodes[n.children[0]].typ]; ok && (op.prec == 3 || op.prec == 4) && l.prec == op.prec {
		left = "(" + left + ")" // comparisons don't chain: (x = "") = false
	}
	if op.prec >= 7 { // Script Editor parenthesizes references in arithmetic
		if dc.isArithRef(n.children[0]) {
			left = "(" + left + ")"
		}
		if dc.isArithRef(n.children[1]) {
			right = "(" + right + ")"
		}
	}
	if r, ok := dc.nodes[n.children[1]]; ok && op.prec >= 8 && r.typ == nodeCall && !dc.isBuiltin(child0(r)) {
		right = "(" + right + ")" // 2 * (f(x))
	}
	if dc.isMyCall(n.children[0]) && op.prec < 7 {
		left = dc.expr(n.children[0])
	}
	if dc.isMyCall(n.children[1]) && op.prec < 7 {
		right = dc.expr(n.children[1])
	}
	if n.typ == nodeStartsWith || n.typ == nodeEndsWith || n.typ == nodeContains { // coercions tested for containment
		if c, ok := dc.nodes[n.children[0]]; ok && c.typ == nodeCoerce {
			left = "(" + dc.expr(n.children[0]) + ")"
		}
		if c, ok := dc.nodes[n.children[1]]; ok && c.typ == nodeCoerce {
			right = "(" + dc.expr(n.children[1]) + ")"
		}
	}
	return left + " " + op.tok + " " + right
}

// lineExpr renders a source-level wrapper: parentheses, the article "the", or a `¬` break.
func (dc *decompState) lineExpr(n nodeRec) string {
	ch := firstPositive(n)
	if ch == 0 {
		return "()"
	}
	// Breaks inside a continued expression indent one level deeper.
	deepen := n.flags&(flagContinuation|flagPossessive) == flagContinuation
	if deepen {
		dc.contDepth++
	}
	inner := dc.expr(ch)
	if deepen {
		dc.contDepth--
	}
	if n.flags&flagThe != 0 {
		inner = "the " + inner
	}
	if n.flags&flagParens != 0 {
		inner = "(" + inner + ")"
	}
	if n.flags&flagContinuation != 0 {
		if n.flags&flagPossessive != 0 {
			inner += dc.contMark() // `¬` after this expression
		} else {
			inner = dc.contMark() + inner // `¬` before it
		}
	}
	return inner
}

// notExpr renders not, folded into "does not contain", "is not in", and so on.
func (dc *decompState) notExpr(n nodeRec) string {
	if inner, ok := dc.nodes[child(n, 0)]; ok && len(inner.children) == 2 {
		a, b := inner.children[0], inner.children[1]
		verb := ""
		switch {
		case inner.typ == nodeContains && inner.flags&flagAltSyntax != 0:
			a, b, verb = b, a, "is not in"
		case inner.typ == nodeContains:
			verb = "does not contain"
		case inner.typ == nodeEndsWith:
			verb = "does not end with"
		case inner.typ == nodeStartsWith && inner.flags == flagThe:
			verb = "does not begin with"
		case inner.typ == nodeStartsWith:
			verb = "does not start with"
		}
		if verb != "" {
			p := binOps[inner.typ].prec
			left := dc.sub(a, p)
			if dc.isMyCall(a) {
				left = dc.expr(a)
			}
			right := dc.sub(b, p+1)
			if dc.isMyCall(b) {
				right = dc.expr(b) // x is not in my list
			}
			return left + " " + verb + " " + right
		}
	}
	if dc.isMyCall(child(n, 0)) {
		return "not " + dc.expr(child(n, 0)) // not my f()
	}
	if dc.isCommand(child(n, 0)) {
		return "not (" + dc.expr(child(n, 0)) + ")" // not (exists x)
	}
	return "not " + dc.sub(child(n, 0), precNot)
}

// negateExpr renders a unary minus.
func (dc *decompState) negateExpr(n nodeRec) string {
	if c, ok := dc.nodes[child(n, 0)]; ok && (dc.isOfRef(child(n, 0)) || c.typ == nodeCall) {
		return "-(" + dc.expr(child(n, 0)) + ")" // -(length of s), -(f(x))
	}
	return "-" + dc.sub(child(n, 0), precAtom)
}

// coerceExpr renders a coercion: value as class.
func (dc *decompState) coerceExpr(n nodeRec) string {
	if len(n.children) < 2 {
		return "<as>"
	}
	left := dc.sub(n.children[0], precAs)
	if dc.beta {
		// Beta files store no parentheses, and as binds tighter than
		// the arithmetic operators other than ^.
		left = dc.sub(n.children[0], binOps[nodePow].prec)
		if c, ok := dc.nodes[n.children[0]]; ok && c.typ == nodeOf {
			left = "(" + left + ")" // (word after selection) as styled text
		}
	}
	if dc.isMyCall(n.children[0]) {
		left = dc.expr(n.children[0])
	}
	return left + " as " + dc.expr(n.children[1])
}

// ofExpr renders a property or element of a container: part of container.
func (dc *decompState) ofExpr(id nodeID, n nodeRec) string {
	if len(n.children) < 2 {
		return "<of>"
	}
	if n.flags&(flagPossessive|flagAltSyntax) != 0 {
		dc.targetCall(n.children[0]) // a call with a target: x's foo:y, my foo:y
	}
	if c, ok := dc.nodes[dc.unwrapBreak(n.children[1])]; ok && c.typ == nodeMe && n.flags&flagAltSyntax != 0 {
		// A `¬` break before `my` wraps `me`; Script Editor drops it.
		p, ok := dc.nodes[n.children[0]]
		parens := ok && (binOps[p.typ].tok != "" || (p.typ == nodeOf && dc.isInterleavedCall(child0(p))))
		saved := dc.inMy
		dc.inMy = parens
		part := dc.expr(n.children[0])
		dc.inMy = saved
		if parens {
			part = "(" + part + ")"
		}
		return "my " + part
	}
	if n.flags&flagPossessive != 0 {
		return dc.possessiveExpr(id, n)
	}
	if p, ok := dc.nodes[n.children[0]]; ok && (p.typ == nodeBefore || p.typ == nodeAfter) {
		// Insertion location: `before x`, `after x`, `front of x`, `back of x`.
		words := map[byte]string{nodeBefore: "before ", nodeAfter: "after "}
		switch p.flags & (flagThe | flagAltSyntax | flagPossessive) {
		case flagThe:
			words = map[byte]string{nodeBefore: "front of ", nodeAfter: "back of "}
		case flagThe | flagAltSyntax:
			words = map[byte]string{nodeBefore: "in front of ", nodeAfter: "in back of "}
		case flagThe | flagPossessive:
			words = map[byte]string{nodeBefore: "in front of ", nodeAfter: "behind "}
		}
		prefix := ""
		if c := child0(p); dc.osCode[c] != "" && dc.osCode[c] != "insl" {
			prefix = dc.className(c) + " " // insertion point before x
		}
		return prefix + words[p.typ] + dc.expr(n.children[1])
	}
	container := dc.expr(n.children[1])
	if c, ok := dc.nodes[n.children[1]]; dc.isCommand(n.children[1]) || dc.isLabeledCall(n.children[1]) || dc.endsInInterleavedCall(n.children[1]) || ok && (c.typ == nodeCoerce || c.typ == nodeWhose || c.typ == nodeRefTo || binOps[c.typ].tok != "") {
		container = "(" + container + ")" // hours of (current date), x of (a & b), item 2 of (f of x by y)
	}
	part := dc.expr(n.children[0])
	if p, ok := dc.nodes[n.children[0]]; ok && p.typ == nodeLiteral && dc.osCode[child0(p)] != "" {
		part = dc.nameAs(child0(p), kindProperty) // old compilers: a literal property code
	}
	if n.flags&(flagThe|flagOldOf) == flagThe {
		return part + " in " + container
	}
	if dc.propertyRefs[id] && strings.HasPrefix(part, "«class ") && dc.isAppLiteral(n.children[1]) {
		// «class x» of application "A" compiles to a constant reference
		// when A's dictionary is missing; «property x» stays a property.
		part = "«property " + strings.TrimPrefix(part, "«class ")
	}
	return part + " of " + container
}

// constantTerms holds the property terms that alone name a variable or
// constant of AppleScript, so a property of the tell target needs its:
// its result, its hours.
var constantTerms = map[string]bool{"rslt": true, "hour": true, "min ": true, "days": true, "week": true}

// possessiveExpr renders an of reference written as x's part, its part, or a bare property of the tell target.
func (dc *decompState) possessiveExpr(id nodeID, n nodeRec) string {
	if c, ok := dc.nodes[n.children[1]]; ok && c.typ == nodeIt && n.flags&flagImplicitIts != 0 {
		if code := dc.osCode[child0(dc.nodes[n.children[0]])]; dc.className4(code) == "" && !constantTerms[code] {
			part := dc.expr(n.children[0])
			if dc.fromBytecode && strings.HasPrefix(part, "«") {
				// Alone, «class x» compiles as a class; its keeps
				// it a property when the app's dictionary is missing.
				return "its " + part
			}
			if vars := dc.itsVars[id]; vars[strings.ToLower(part)] || vars["#"+code] {
				return "its " + part // a variable of the handler has the name
			}
			return part // name: a property of the tell target
		}
		return "its " + dc.expr(n.children[0]) // its file: file alone is the class
	}
	if c, ok := dc.nodes[n.children[1]]; ok && c.typ == nodeIt {
		if n.flags&flagAltSyntax != 0 {
			return "it's " + dc.expr(n.children[0]) // kept by old compilers
		}
		if p, ok := dc.nodes[n.children[0]]; ok && p.typ == nodeOf && dc.isInterleavedCall(child0(p)) {
			return "its (" + dc.expr(n.children[0]) + ")"
		}
		return "its " + dc.expr(n.children[0])
	}
	inMy := dc.inMy
	dc.inMy = false
	container := dc.expr(n.children[1])
	dc.inMy = inMy
	if c, ok := dc.nodes[n.children[1]]; ok && (c.typ == nodeCoerce || binOps[c.typ].tok != "" || dc.isCommand(n.children[1]) || dc.isOfRef(n.children[1]) && c.flags&flagPossessive == 0 && dc.isTargetedCall(n.children[0])) {
		container = "(" + container + ")" // (a & b)'s length, (class "X" of y)'s f()
	} else if ok && !inMy && c.typ != nodeLine && dc.endsInInterleavedCall(n.children[1]) {
		container = "(" + container + ")" // (x's foo:y)'s bar
	}
	return container + "'s " + dc.expr(n.children[0])
}

// everyExpr renders every class, or its plural.
func (dc *decompState) everyExpr(n nodeRec) string {
	if len(n.children) == 0 {
		return "every <>"
	}
	if n.flags&flagAltSyntax != 0 {
		return dc.pluralOf(n.children[0])
	}
	return "every " + dc.className(n.children[0])
}

// indexExpr renders an element by index: class index, first class, and so on.
func (dc *decompState) indexExpr(n nodeRec) string {
	if len(n.children) < 2 {
		return "<elem>"
	}
	if dc.osCode[n.children[0]] == "capp" {
		if lit, ok := dc.nodes[n.children[1]]; ok && lit.typ == nodeLiteral {
			if t, ok := dc.wrappedText(child0(lit)); ok {
				if renamed, ok := renamedApp(t); ok {
					return "application " + quoteAS(renamed)
				}
			}
		}
	}
	if n.flags&flagNumericOrdinal != 0 {
		if idx, ok := dc.nodes[n.children[1]]; ok && idx.typ == nodeLiteral && len(idx.children) > 0 {
			if v, ok := dc.intByRef[idx.children[0]]; ok && v > 0 {
				return numericOrdinal(v) + " " + dc.className(n.children[0])
			}
		}
	}
	if n.flags&(flagAltSyntax|flagThe) != 0 {
		if idx, ok := dc.nodes[n.children[1]]; ok && idx.typ == nodeLiteral && len(idx.children) > 0 {
			if v, ok := dc.intByRef[idx.children[0]]; ok {
				words := ordinals
				if n.flags&flagThe != 0 {
					words = map[int]string{1: "front", -1: "back"}
				}
				if w := words[v]; w != "" {
					return w + " " + dc.className(n.children[0])
				}
			}
		}
	}
	class := dc.className(n.children[0])
	if dc.osCode[n.children[0]] == "****" {
		class = "any" // any button: anything, indexed by a class
	}
	if dc.isOfRef(n.children[1]) {
		// column (item i of L) of …: unparenthesized, the of would
		// apply to the whole element reference.
		return class + " (" + dc.expr(n.children[1]) + ")"
	}
	return class + " " + dc.sub(n.children[1], precAtom)
}

// rangeExpr renders a range of elements: class from thru to.
func (dc *decompState) rangeExpr(n nodeRec) string {
	if len(n.children) < 3 {
		return "<range>"
	}
	cls := dc.pluralOf(n.children[0])
	old := n.flags&flagOldOf != 0
	if old && !dc.isIntLiteral(n.children[1]) || !old && n.flags&flagThe == 0 && !(dc.isIntLiteral(n.children[1]) && dc.isIntLiteral(n.children[2])) {
		// `characters from x to y`; with two numbers it prints as thru.
		// Old compilers set flagOldOf on every range, with flags 0x300 or
		// 0x600, and osadecompile prints those with from unless they
		// start with a number. A raw code keeps its every here.
		return cls + " from " + dc.sub(n.children[1], precAtom) + " to " + dc.sub(n.children[2], precAtom)
	}
	if strings.HasPrefix(cls, "every «") {
		cls = strings.TrimPrefix(cls, "every ") // raw codes: «class x» 1 thru 2
	}
	thru := " thru "
	if n.flags&flagAltSyntax != 0 && !old {
		thru = " through "
	}
	return cls + " " + dc.rangeBound(n.children[1], n.children[0]) + thru + dc.rangeBound(n.children[2], n.children[0])
}

// keyExpr renders an element by key: class id x, class named x.
func (dc *decompState) keyExpr(n nodeRec) string {
	if len(n.children) < 2 {
		return "<by-id>"
	}
	form := " id "
	if len(n.children) > 2 {
		switch dc.osCode[n.children[2]] {
		case "name":
			form = " named "
		case "indx":
			form = " index "
		}
	}
	if dc.isOfRef(n.children[1]) {
		return dc.className(n.children[0]) + form + "(" + dc.expr(n.children[1]) + ")" // row id (item i of L)
	}
	return dc.className(n.children[0]) + form + dc.sub(n.children[1], precAtom)
}

// whoseExpr renders a filter: every X whose condition.
func (dc *decompState) whoseExpr(n nodeRec) string {
	if len(n.children) < 2 {
		return "<filter>"
	}
	kw := " whose "
	switch {
	case n.flags&flagAltSyntax != 0:
		kw = " where "
	case n.flags&flagPossessive != 0:
		kw = " that "
	}
	return dc.expr(n.children[0]) + kw + dc.expr(n.children[1])
}

// recordExpr renders a record literal from its chain of [key, value, next] cells.
func (dc *decompState) recordExpr(n nodeRec) string {
	var fields []string
	ref := child(n, 0)
	seen := make(map[nodeID]bool)
	for ref > 0 && !seen[ref] {
		seen[ref] = true
		cell, ok := dc.paramMap[ref]
		if !ok || len(cell) != 3 {
			break
		}
		fields = append(fields, dc.name(cell[0])+":"+dc.expr(cell[1]))
		ref = cell[2]
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// sub renders child id, parenthesizing it if it is an operator binding
// looser than minPrec. Explicit source parentheses ('l') are kept as-is.
func (dc *decompState) sub(id nodeID, minPrec int) string {
	if dc.isCommand(id) {
		return "(" + dc.expr(id) + ")"
	}
	s := dc.expr(id)
	if dc.prec(id) < minPrec || (minPrec >= precAtom || dc.fromBytecode) && dc.isLabeledCall(id) {
		// file (f of x at y), named (f for x), (f given h:g) as text: a
		// labeled call takes the rest of the line as its parameters.
		return "(" + s + ")"
	}
	return s
}

// prec returns the binding precedence of the expression rooted at id.
func (dc *decompState) prec(id nodeID) int {
	if dc.helperDepth > maxNesting {
		return precAtom // damaged file: cyclic references
	}
	dc.helperDepth++
	defer func() { dc.helperDepth-- }()
	n, ok := dc.nodes[id]
	if !ok {
		return precAtom
	}
	if op, ok := binOps[n.typ]; ok {
		return op.prec
	}
	switch n.typ {
	case nodeCall: // interleaved calls (`x's foo:y`) are parenthesized as operands
		if _, ok := dc.interleaved(n); ok && dc.targeted[id] {
			return -1
		}
	case nodeOf:
		if dc.isMyCall(id) {
			return -1
		}
		if n.flags&flagPossessive != 0 {
			return dc.prec(child0(n))
		}
	case nodeNot:
		return precNot
	case nodeCoerce:
		return precAs
	case nodeWhose: // a whose clause runs to the end of the expression
		return 0
	}
	return precAtom
}

// targetCall marks id, if it is a user handler call, as having an explicit
// target so that it renders with interleaved syntax.
func (dc *decompState) targetCall(id nodeID) {
	n, ok := dc.nodes[id]
	if ok && n.typ == nodeLine {
		// After one `¬` the call is still foo:x; after two, foo_(x).
		id = firstPositive(n)
		n, ok = dc.nodes[id]
	}
	if ok && n.typ == nodeCall {
		if dc.targeted == nil {
			dc.targeted = map[nodeID]bool{}
		}
		dc.targeted[id] = true
	}
}

// isOfRef reports whether id is a bare `x of y` reference (not my/its/'s).
func (dc *decompState) isOfRef(id nodeID) bool {
	n, ok := dc.nodes[id]
	if !ok || n.typ != nodeOf || n.flags&flagThe != 0 || dc.isMyCall(id) {
		return false
	}
	if p, ok := dc.nodes[child0(n)]; ok && (p.typ == nodeBefore || p.typ == nodeAfter) {
		return false
	}
	return true
}

// isArithRef reports whether id is a reference that Script Editor puts in
// parentheses inside arithmetic: `(x of y) + 1`, `(x's y) + 1`, `(item v) - 2`.
func (dc *decompState) isArithRef(id nodeID) bool {
	if n, ok := dc.nodes[id]; ok && n.typ == nodeIndex {
		return true
	}
	return dc.isOfRef(id)
}

// unwrapBreak skips a wrapper that only records a `¬` break before id.
func (dc *decompState) unwrapBreak(id nodeID) nodeID {
	if n, ok := dc.nodes[id]; ok && n.typ == nodeLine && n.flags&(flagParens|flagThe) == 0 && n.flags&flagContinuation != 0 {
		return firstPositive(n)
	}
	return id
}

// unwrap skips 'l' wrappers (parentheses, the, continuations) around id.
func (dc *decompState) unwrap(id nodeID) nodeID {
	for range 16 {
		n, ok := dc.nodes[id]
		if !ok || n.typ != nodeLine {
			break
		}
		id = firstPositive(n)
	}
	return id
}

// endsInInterleavedCall reports whether id renders as a targeted interleaved
// call (x's foo:y), which needs parentheses before another 's.
func (dc *decompState) endsInInterleavedCall(id nodeID) bool {
	if dc.helperDepth > maxNesting {
		return false // damaged file: cyclic references
	}
	dc.helperDepth++
	defer func() { dc.helperDepth-- }()
	n, ok := dc.nodes[id]
	if !ok {
		return false
	}
	if n.typ == nodeOf && n.flags&(flagPossessive|flagAltSyntax) != 0 {
		return dc.endsInInterleavedCall(child0(n))
	}
	return n.typ == nodeCall && dc.targeted[id] && dc.isInterleavedCall(id)
}

// isParenExpr reports whether an 'l' node is a parenthesized expression used
// as a statement, rather than a (possibly commented) source line.
func (dc *decompState) isParenExpr(n nodeRec) bool {
	_, comment := dc.comments[child(n, 1)]
	return n.typ == nodeLine && n.flags&flagParens != 0 && !comment
}

// isInterleavedCall reports whether id (possibly parenthesized) is a user
// handler call that renders with interleaved syntax.
func (dc *decompState) isInterleavedCall(id nodeID) bool {
	n, ok := dc.nodes[id]
	for steps := 0; ok && n.typ == nodeLine && steps < 64; steps++ {
		id = firstPositive(n)
		n, ok = dc.nodes[id]
	}
	if !ok || n.typ != nodeCall || dc.isBuiltin(child0(n)) {
		return false
	}
	_, inter := dc.interleaved(n)
	return inter
}

// isMyCall reports whether id is `my handler(…)`.
func (dc *decompState) isMyCall(id nodeID) bool {
	n, ok := dc.nodes[id]
	if !ok || n.typ != nodeOf {
		return false
	}
	c, ok := dc.nodes[dc.unwrapBreak(child(n, 1))]
	return ok && c.typ == nodeMe && n.flags&flagAltSyntax != 0
}

// rangeBound renders one end of a range of class: text my i thru -1, but
// text (my f(x)) thru -1.
func (dc *decompState) rangeBound(id, class nodeID) string {
	if b, ok := dc.nodes[id]; ok && !dc.fromBytecode && b.typ == nodeIndex && b.flags == 0 && len(b.children) == 2 {
		if code, ok := dc.osCode[b.children[0]]; ok && code == dc.osCode[class] {
			id = b.children[1] // text 1 thru -5, stored as text 1 thru (text -5)
		}
	}
	if dc.isMyCall(id) {
		if c, ok := dc.nodes[child0(dc.nodes[id])]; !ok || c.typ != nodeCall {
			return dc.expr(id)
		}
	}
	if dc.isOfRef(id) || dc.isLabeledCall(id) {
		return "(" + dc.expr(id) + ")" // text (length of s) thru -1
	}
	if b, ok := dc.nodes[id]; ok && dc.fromBytecode && b.typ == nodeIndex {
		// text (text item 2) thru (text item -1) of p compiles differently
		// from the same without parentheses.
		return "(" + dc.expr(id) + ")"
	}
	return dc.sub(id, precAtom)
}

// isLabeledCall reports whether id calls one of the script's own handlers
// with labeled parameters: mk of x by y.
func (dc *decompState) isLabeledCall(id nodeID) bool {
	n, ok := dc.nodes[id]
	return ok && n.typ == nodeCall && len(n.children) > 2 && !dc.isBuiltin(n.children[0]) && child(n, 2) != 0
}

// isAppLiteral reports whether id is an application specifier literal.
func (dc *decompState) isAppLiteral(id nodeID) bool {
	n, ok := dc.nodes[id]
	if !ok || n.typ != nodeLiteral {
		return false
	}
	_, app := dc.appByID[child0(n)]
	return app
}

// mentionsLabel reports whether expression id uses a variable named like
// one of the current command's parameter labels.
func (dc *decompState) mentionsLabel(id nodeID, depth int) bool {
	n, ok := dc.nodes[id]
	if !ok || depth > 64 {
		return false
	}
	if n.typ == nodeVar {
		return dc.cmdLabels[strings.ToLower(dc.name(child0(n)))] // a name, or a term as a name
	}
	for _, c := range n.children {
		if c > 0 && dc.mentionsLabel(c, depth+1) {
			return true
		}
	}
	return false
}
