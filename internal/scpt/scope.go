package scpt

import (
	"fmt"
	"strings"
)

// name resolves a negative ref to an identifier, command, or term name.
func (dc *decompState) name(ref nodeID) string {
	return dc.nameAs(ref, kindValue)
}

// className resolves ref in class position (every X, X 1, …).
func (dc *decompState) className(ref nodeID) string {
	return dc.nameAs(ref, kindClass)
}

func (dc *decompState) nameAs(ref nodeID, kind termKind) string {
	if dc.wrapType[ref] == wrapAppTerm {
		// A term compiled against a specific application's dictionary.
		if w := dc.wraps[ref]; len(w) == 2 {
			if app := dc.appOf(w[1]); app != "" {
				dc.scopes = append(dc.scopes, app)
				defer func() { dc.scopes = dc.scopes[:len(dc.scopes)-1] }()
			}
			return dc.nameAs(w[0], kind)
		}
	}
	if name := dc.refName[ref]; name != "" {
		if dc.verbatim[ref] {
			return name
		}
		if dc.piped[ref] || dc.isTermWord(name) {
			if key := dc.identKey[ref]; key != "" {
				return pipe(key)
			}
			return pipe(name)
		}
		return quoteIdent(name)
	}
	if code, ok := dc.evCode[ref]; ok {
		return dc.eventName(code)
	}
	if code, ok := dc.osCode[ref]; ok {
		if enum, ok := dc.osEnum[ref]; ok {
			for _, d := range dc.inScope() {
				if name, ok := d.qenums[enum+"/"+code]; ok {
					return name
				}
			}
		}
		if enum, ok := dc.osEnum[ref]; ok && enum != "enum" && enum != "boov" && enum != "type" && enum != "****" {
			// A typed constant from an enumeration nobody in scope defines.
			return "«constant " + rawCode(enum) + rawCode(code) + "»"
		}
		name := dc.term(code, kind)
		if enum, ok := dc.osEnum[ref]; ok && enum == "****" && strings.HasPrefix(name, "«") {
			return "«constant ****" + rawCode(code) + "»" // an untyped constant with no name in scope
		}
		return name
	}
	return fmt.Sprintf("<ref%d>", ref)
}

// className4 returns the class name for a code in scope, or "".
func (dc *decompState) className4(code string) string {
	for _, d := range dc.inScope() {
		if d == nil || d == builtinDict {
			continue
		}
		if name, ok := d.classes[code]; ok {
			return name
		}
	}
	return ""
}

// anyTerm4 names a code by a class or else an AppleScript property.
func (dc *decompState) anyTerm4(code string) string {
	if name := dc.className4(code); name != "" {
		return name
	}
	if name := dc.dictSet()["AppleScript"].props[code]; name != "" {
		return name // time:, but not application properties
	}
	if dc.noAdditions {
		return ""
	}
	return dc.dictSet()[""].props[code] // Standard Additions: path:
}

// kindOrder lists the namespaces searched for a term of the given kind.
func kindOrder(kind termKind) []func(*dict) map[string]string {
	props := func(d *dict) map[string]string { return d.props }
	classes := func(d *dict) map[string]string { return d.classes }
	enums := func(d *dict) map[string]string { return d.enums }
	// osadecompile names a plain code or a class only by a class or
	// property: a code that only a constant has, such as path to's control
	// panels folder, «class ctrl», which the Finder dropped, or its
	// desktop, «class desk», prints raw.
	switch {
	case kind == kindProperty:
		return []func(*dict) map[string]string{props, classes}
	case kind == kindClass && macOS != 0:
		return []func(*dict) map[string]string{classes, props}
	case kind == kindClass:
		return []func(*dict) map[string]string{classes, props, enums}
	case macOS != 0:
		return []func(*dict) map[string]string{props, classes}
	}
	return []func(*dict) map[string]string{props, classes, enums}
}

// resolvable reports whether ref names anything.
func (dc *decompState) resolvable(ref nodeID) bool {
	if dc.wrapType[ref] == wrapAppTerm {
		return true
	}
	_, a := dc.refName[ref]
	_, b := dc.evCode[ref]
	_, c := dc.osCode[ref]
	return a || b || c
}

// usesWithoutAdditions reports whether the script has `use` statements but
// none for scripting additions.
func (dc *decompState) usesWithoutAdditions() bool {
	uses, additions := false, false
	for _, n := range dc.nodes {
		if n.typ != nodeUse {
			continue
		}
		uses = true
		if t, ok := dc.nodes[child(n, 1)]; ok && t.typ == nodeEvery && dc.osCode[child0(t)] == "osax" {
			additions = true
		}
	}
	return uses && !additions
}

// usedApps returns the applications that `use` statements name.
//
// A use statement inside a script object imports its terms only there: see
// scriptUses.
func (dc *decompState) usedApps() []string {
	inner := map[nodeID]bool{}
	for _, id := range dc.nodeOrder {
		if n := dc.nodes[id]; n.typ == nodeScript {
			dc.walkNodes(child(n, 1), inner)
		}
	}
	var apps []string
	for _, id := range dc.nodeOrder {
		if n := dc.nodes[id]; n.typ == nodeUse && !inner[id] {
			if app := dc.appOf(child(n, 1)); app != "" {
				apps = append(apps, app)
			}
		}
	}
	return apps
}

// scriptUses returns the applications that use statements import in the
// script object whose body is body, outside the script objects it holds.
func (dc *decompState) scriptUses(body nodeID) []string {
	var apps []string
	dc.walkTree(body, map[nodeID]bool{}, func(id nodeID, n nodeRec) bool {
		if n.typ == nodeUse {
			if app := dc.appOf(child(n, 1)); app != "" {
				apps = append(apps, app)
			}
		}
		return id == body || n.typ != nodeScript
	})
	return apps
}

// walkNodes adds id and every node below it to seen.
func (dc *decompState) walkNodes(id nodeID, seen map[nodeID]bool) {
	dc.walkTree(id, seen, func(nodeID, nodeRec) bool { return true })
}

// walkTree calls visit for id and the nodes below it, through lists too,
// once each; it stops below a node for which visit returns false.
func (dc *decompState) walkTree(id nodeID, seen map[nodeID]bool, visit func(nodeID, nodeRec) bool) {
	if id <= 0 || seen[id] {
		return
	}
	seen[id] = true
	var below []nodeID
	if n, ok := dc.nodes[id]; ok {
		if !visit(id, n) {
			return
		}
		below = n.children
	} else if entry, ok := dc.paramMap[id]; ok {
		below = entry
	}
	for _, c := range below {
		dc.walkTree(c, seen, visit)
	}
}

// isTermWord reports whether a user identifier spells a term in scope, so
// that it must be written |piped| to stay an identifier.
func (dc *decompState) isTermWord(name string) bool {
	lower := strings.ToLower(name)
	if dc.cmdLabels[lower] {
		return true // display alert "a" message (|message| of r)
	}
	// Only the innermost application's terms clash, even when its
	// dictionary is unknown.
	var app *dict
	if len(dc.scopes) > 0 {
		app = dc.scopeDict(dc.scopes[len(dc.scopes)-1])
	}
	for _, d := range dc.inScope() {
		if d != coreDict && d != builtinDict && d != dc.dictSet()[""] && d != dc.dictSet()["AppleScript"] && d != app {
			continue
		}
		if d == dc.dictSet()["AppleScript"] && terms.typeNames[lower] && !dc.noAdditions {
			return true
		}
		if d == builtinDict || d == coreDict || (d == dc.dictSet()["AppleScript"] && terms.unpiped[lower]) {
			continue
		}
		if d == dc.dictSet()[""] && dc.noAdditions {
			continue // Standard Additions words only clash when they are loaded
		}
		if d.hasWord(lower) {
			return true
		}
	}
	return false
}

// isBuiltin reports whether ref is a command defined by a dictionary rather
// than a user handler.
func (dc *decompState) isBuiltin(ref nodeID) bool {
	_, user := dc.refName[ref]
	_, ev := dc.evCode[ref]
	return ev && !user
}

// scopeDict returns the terminology of the application named scope.
func (dc *decompState) scopeDict(scope string) *dict {
	if strings.HasPrefix(scope, "/") || strings.Contains(scope, ":") && !strings.Contains(scope, "://") {
		// An application named by its path: "/System/Applications/Music.app".
		scope = scope[strings.LastIndexAny(strings.TrimRight(scope, "/:"), "/:")+1:]
		scope = strings.TrimSuffix(strings.TrimRight(scope, "/:"), ".app")
	}
	// An application specifier saved as an alias names the bundle:
	// application "AppleScript Editor.app".
	scope = strings.TrimSuffix(scope, ".app")
	if strings.HasPrefix(scope, "http://") || strings.HasPrefix(scope, "https://") {
		scope = webServiceScope
	}
	switch {
	case dc.classic:
		if alias, ok := renames[scope]; ok {
			scope = alias.to
		}
		return dc.dictSet()[scope]
	case scope == webServiceScope, scope == "", scope == "AppleScript", scope == "CocoaStandard":
		return dc.dictSet()[scope]
	}
	if renamed, ok := renamedApp(scope); ok {
		scope = renamed
	}
	// osadecompile names an application's terms only when it finds the
	// application, so an application that the version imitated lacks
	// prints raw codes: Xcode on a new install.
	if !appPresent(scope) {
		return nil
	}
	if d := dc.dictSet()[dictName(scope)]; d != nil || macOS != 0 {
		return d
	}
	return installedDict(scope)
}

// inScope returns the dictionaries to search, innermost tell target first,
// then the AppleScript built-ins and the always-loaded dictionaries.
func (dc *decompState) inScope() []*dict {
	// Only the innermost application's terminology is in scope.
	var out []*dict
	if len(dc.scopes) > 0 {
		if d := dc.scopeDict(dc.scopes[len(dc.scopes)-1]); d != nil {
			out = append(out, d)
		}
	}
	return append([]*dict{coreDict}, append(out, dc.dictSet()[""], dc.dictSet()["AppleScript"], builtinDict)...)
}

// term names a four-char code, falling back to raw «class xxxx» syntax.
func (dc *decompState) term(code string, kind termKind) string {
	// Tell targets' dictionaries win outright; among the always-loaded ones
	// (Standard Additions, Cocoa, AppleScript) the term kind decides, so a
	// property beats a constant with the same code.
	var global []*dict
	for _, d := range dc.inScope() {
		if d == nil {
			continue
		}
		if d == dc.dictSet()[""] || d == dc.dictSet()["AppleScript"] || d == builtinDict {
			global = append(global, d)
			continue
		}
		if name := d.lookup(code, kind); name != "" {
			return name
		}
	}
	for _, m := range kindOrder(kind) {
		for _, d := range global {
			if name, ok := m(d)[code]; ok {
				return name
			}
		}
	}
	if name, ok := terms.synonymTerms[code]; ok {
		return name
	}
	return "«class " + rawCode(code) + "»"
}

// isClassCode reports whether a dictionary in scope has a class with code.
func (dc *decompState) isClassCode(code string) bool {
	for _, d := range dc.inScope() {
		if d == nil || d == builtinDict {
			continue
		}
		if _, ok := d.classes[code]; ok {
			return true
		}
	}
	return false
}

// pluralOf returns the plural form of the class behind ref.
func (dc *decompState) pluralOf(ref nodeID) string {
	if code, ok := dc.osCode[ref]; ok {
		for _, d := range dc.inScope() {
			if d == nil {
				continue
			}
			if p := d.plurals[code]; p != "" {
				return p
			}
			if _, ok := d.classes[code]; ok {
				if name := d.classes[code]; d == dc.dictSet()["AppleScript"] && plural(name) != name {
					// AppleScript's own terminology lists every plural
					// it has: selection-object has none. Text classes,
					// such as styled text, are their own plurals.
					return "every " + name
				}
				break
			}
			if name, ok := d.props[code]; ok && d != builtinDict && !dc.isClassCode(code) {
				// A property, such as the Finder's container window,
				// has no plural form.
				return "every " + name
			}
		}
	}
	if dc.osCode[ref] == "type" {
		return "types" // not "type classes"
	}
	name := dc.className(ref)
	if strings.HasPrefix(name, "«") {
		return "every " + name // raw codes have no plural form
	}
	return plural(name)
}

func (dc *decompState) eventName(code string) string {
	for _, d := range dc.inScope() {
		if d == nil {
			continue
		}
		if name, ok := d.events[code]; ok {
			return name
		}
	}
	if name, ok := terms.synonymEvents[code]; ok {
		return name
	}
	return "«event " + code + "»"
}

// paramLabel names a command's keyword parameter.
func (dc *decompState) paramLabel(event string, ref nodeID) string {
	code, ok := dc.osCode[ref]
	if !ok {
		return dc.name(ref)
	}
	for _, d := range dc.inScope() {
		if d == nil {
			continue
		}
		if name, ok := d.params[event+"/"+code]; ok {
			return name
		}
	}
	// A label that no dictionary gives this command keeps its code, as
	// osadecompile prints it: open x given «class usin»:y, not open x
	// until y, which is read's label. Outside --macos a label is named
	// when the command has a parameter by that name under another code,
	// as classic choose file name's with prompt, or when it's one of the
	// core suite's, which read the same on any command.
	if name, ok := paramNames[code]; ok && macOS == 0 && !strings.HasPrefix(dc.eventName(event), "«") && (coreParams[code] || dc.hasParam(event, name)) {
		return name
	}
	return "«class " + rawCode(code) + "»"
}

// hasParam reports whether a dictionary in scope gives command event a
// parameter called name.
func (dc *decompState) hasParam(event, name string) bool {
	for _, d := range dc.inScope() {
		if d == nil {
			continue
		}
		for key, label := range d.params {
			if label == name && strings.HasPrefix(key, event+"/") {
				return true
			}
		}
	}
	return false
}

// Wrapper (0x0e) record types.
const (
	wrapText      = 0xb1 // string literal: [text record]
	wrapItems     = 0x00 // the items of a precompiled list
	wrapList      = 0x04 // precompiled list: [count, items]
	wrapObject    = 0x14 // precompiled object reference: [reference]
	wrapSpecifier = 0x15 // object specifier: [container, key]
	wrapEvery     = 0x16 // every element of a class: [container, class]
	wrapNamed     = 0x18 // element by name or index: [container, class, name]
	wrapAppTerm   = 0x7a // term from an application's dictionary: [term, application]
	wrapOptional  = 0x7c // optional handler parameter: [_, _, parameter, _, default]
)

// wrappedText returns the string behind a literal payload ref: a 0x0e wrapper
// whose child is the 0x11 text record. The legacy scanner does not record
// wrappers, but the text record always directly follows its wrapper.
func (dc *decompState) wrappedText(id nodeID) (string, bool) {
	if w, ok := dc.wraps[id]; ok && len(w) > 0 {
		t, ok := dc.textByID[w[0]]
		return t, ok
	}
	t, ok := dc.textByID[id+1]
	return t, ok
}

// appOf returns the application name targeted by expression id, if it is an
// application specifier.
func (dc *decompState) appOf(id nodeID) string {
	if dc.helperDepth > maxNesting {
		return "" // damaged file: cyclic references
	}
	dc.helperDepth++
	defer func() { dc.helperDepth-- }()
	if app, ok := dc.appByID[id]; ok {
		return strings.TrimSuffix(app, ".app")
	}
	n, ok := dc.nodes[id]
	if !ok {
		return ""
	}
	switch n.typ {
	case nodeLiteral, nodeLine:
		return dc.appOf(firstPositive(n))
	case nodeOf: // … of application "X"
		return dc.appOf(child(n, 1))
	case nodeKey: // application id "com.example.App"
		if len(n.children) >= 2 && dc.osCode[n.children[0]] == "capp" {
			if lit, ok := dc.nodes[dc.unwrap(n.children[1])]; ok && lit.typ == nodeLiteral {
				if t, ok := dc.wrappedText(child(lit, 0)); ok {
					return bundleScope(t)
				}
			}
		}
	case nodeIndex: // application "Name"
		if len(n.children) == 2 && dc.osCode[n.children[0]] == "capp" {
			if lit, ok := dc.nodes[dc.unwrap(n.children[1])]; ok && lit.typ == nodeLiteral {
				if t, ok := dc.wrappedText(child(lit, 0)); ok {
					return strings.TrimSuffix(t, ".app")
				}
			}
		}
	}
	return ""
}
