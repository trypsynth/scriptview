package automator

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// kindNames names each kind of workflow the way Automator's New menu does,
// by its lowercase workflowTypeIdentifier.
var kindNames = map[string]string{
	"com.apple.automator.workflow":           "Workflow",
	"com.apple.automator.application":        "Application",
	"com.apple.automator.servicesmenu":       "Quick Action",
	"com.apple.automator.quickaction":        "Quick Action",
	"com.apple.automator.folderaction":       "Folder Action",
	"com.apple.automator.printplugin":        "Print Plugin",
	"com.apple.automator.imagecaptureplugin": "Image Capture Plugin",
	"com.apple.automator.imagecapture":       "Image Capture Plugin",
	"com.apple.automator.calendaralarm":      "Calendar Alarm",
	"com.apple.automator.icalalarm":          "Calendar Alarm",
	"com.apple.automator.dictation":          "Dictation Command",
}

// inputMethods names Run Shell Script's Pass input setting.
var inputMethods = map[int64]string{0: "to stdin", 1: "as arguments"}

// Listing prints the workflow: its variables, then a comment line for each
// action, in order, with the action's settings under it, and under each
// script action and script variable its script.
func (w *Workflow) Listing() string {
	l := &lister{names: map[string]string{}, first: true}
	for _, v := range w.Variables {
		l.names[v.UUID] = v.DisplayName()
	}
	kind := kindNames[strings.ToLower(w.Kind)]
	if kind == "" {
		kind = "Workflow"
	}
	fmt.Fprintf(&l.b, "-- Automator %s\n\n", kind)
	for _, v := range w.Variables {
		script, detail := v.Script()
		head := fmt.Sprintf("-- Variable %q (%s%s)", v.DisplayName(), variableKind(v.Kind), detail)
		if script == "" {
			if s := variableText(v.Value); s != "" {
				head += ": " + l.subst(s)
			}
		}
		l.block(head, script, nil)
	}
	if len(w.Variables) > 0 {
		l.b.WriteString("\n")
	}
	l.first = true
	for i, a := range w.Actions {
		script, detail := a.Script()
		var flags []string
		if a.IgnoresInput {
			flags = append(flags, "ignores input")
		}
		if a.ShowWhenRun {
			flags = append(flags, "shows when run")
		}
		if a.Disabled {
			flags = append(flags, "disabled")
		}
		if len(flags) > 0 {
			if detail == "" {
				detail = " (" + strings.Join(flags, ", ") + ")"
			} else {
				detail = strings.TrimSuffix(detail, ")") + ", " + strings.Join(flags, ", ") + ")"
			}
		}
		name := cmp.Or(a.Name, a.BundleID, "(unnamed action)")
		var params map[string]any
		if !a.isScript() {
			params = a.Params
		}
		l.block(fmt.Sprintf("-- %d. %s%s", i+1, name, detail), script, params)
	}
	return l.b.String()
}

// lister writes a listing, one block at a time: a heading line, and under
// it the settings or a script. A blank line goes between two blocks when
// either has more than its heading.
type lister struct {
	b        strings.Builder
	names    map[string]string // each variable's name, by UUID
	first    bool              // the next block starts a section
	prevBody bool              // the previous block had more than its heading
}

func (l *lister) block(head, script string, params map[string]any) {
	script = strings.TrimRight(strings.ReplaceAll(script, "\r\n", "\n"), "\n")
	var body strings.Builder
	for _, k := range slices.Sorted(maps.Keys(params)) {
		key := k
		if v, ok := params[k].(string); ok && k == "variableUUID" && l.names[v] != "" {
			key = "variable"
		}
		l.value(&body, "--    ", key, params[k])
	}
	hasBody := script != "" || body.Len() > 0
	if !l.first && (l.prevBody || hasBody) {
		l.b.WriteString("\n")
	}
	l.first = false
	l.b.WriteString(head + "\n")
	l.b.WriteString(body.String())
	if script != "" {
		l.b.WriteString(script + "\n")
	}
	l.prevBody = hasBody
}

// value writes one setting as comment lines: "key: value" for a single
// value, and for a list or dictionary the key, then its items, indented.
// Empty values and nested empty ones are left out.
func (l *lister) value(b *strings.Builder, indent, key string, v any) {
	prefix := indent
	if key != "" {
		prefix += key + ": "
	}
	switch v := v.(type) {
	case nil:
	case string:
		if v == "" && key != "" {
			return
		}
		lines := strings.Split(strings.ReplaceAll(l.subst(v), "\r\n", "\n"), "\n")
		for i, line := range lines {
			if i == 0 {
				b.WriteString(strings.TrimRight(prefix+line, " ") + "\n")
			} else {
				b.WriteString(strings.TrimRight(indent+"  "+line, " ") + "\n")
			}
		}
	case bool, int64:
		fmt.Fprintf(b, "%s%v\n", prefix, v)
	case float64:
		b.WriteString(prefix + strconv.FormatFloat(v, 'g', -1, 64) + "\n")
	case []byte:
		fmt.Fprintf(b, "%s(%d bytes of data)\n", prefix, len(v))
	case []any:
		if len(v) == 0 {
			return
		}
		b.WriteString(strings.TrimRight(prefix, " ") + "\n")
		for _, item := range v {
			l.value(b, indent+"  ", "", item)
		}
	case map[string]any:
		if len(v) == 0 {
			return
		}
		b.WriteString(strings.TrimRight(prefix, " ") + "\n")
		for _, k := range slices.Sorted(maps.Keys(v)) {
			l.value(b, indent+"  ", k, v[k])
		}
	default:
		fmt.Fprintf(b, "%s%v\n", prefix, v)
	}
}

// subst replaces a variable's UUID with its name: a whole value, such as
// a variableUUID setting, or a $(UUID) token in text.
func (l *lister) subst(s string) string {
	if name, ok := l.names[s]; ok {
		return name
	}
	if !strings.Contains(s, "$(") {
		return s
	}
	for uuid, name := range l.names {
		s = strings.ReplaceAll(s, "$("+uuid+")", "$("+name+")")
	}
	return s
}

// variableKinds names the kinds of variable that have no name of their
// own, the way Automator's Variables library does, by the last part of
// the identifier.
var variableKinds = map[string]string{
	"AppleScript":  "AppleScript",
	"ShellScript":  "Shell Script",
	"CurrentDate":  "Current Date",
	"CurrentTime":  "Current Time",
	"CurrentDay":   "Current Day",
	"CurrentMonth": "Current Month",
	"CurrentYear":  "Current Year",
	"HomeFolder":   "Home Folder",
}

// variableKind names a kind of variable: com.apple.Automator.Variable.HomeFolder
// becomes Home Folder. A kind that isn't known gets a space before each
// capital letter after the first.
func variableKind(id string) string {
	last := id[strings.LastIndex(id, ".")+1:]
	if name, ok := variableKinds[last]; ok {
		return name
	}
	var b strings.Builder
	for i, r := range last {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return cmp.Or(b.String(), "Variable")
}

// DisplayName is the variable's name, or the name of its kind when it has
// none.
func (v Variable) DisplayName() string {
	return cmp.Or(v.Name, variableKind(v.Kind))
}

// Script returns the script of an AppleScript or Shell Script variable,
// and for a shell script, its shell as " (shell: /bin/bash)". A Shell
// Script variable keeps its shell on the first line of its value.
func (v Variable) Script() (script, detail string) {
	s, _ := v.Value.(string)
	switch {
	case strings.HasSuffix(v.Kind, ".Variable.AppleScript"):
		return s, ""
	case strings.HasSuffix(v.Kind, ".Variable.ShellScript"):
		shell, script, _ := strings.Cut(s, "\n")
		if shell != "" {
			detail = ", shell: " + shell
		}
		return script, detail
	}
	return "", ""
}

// variableText is a variable's value as text. A list, as a Text variable
// can hold, is joined.
func variableText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, item := range v {
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, "")
	}
	return ""
}

// isScript reports whether the action runs a script that it holds.
func (a Action) isScript() bool {
	_, shell := a.Params["COMMAND_STRING"].(string)
	return shell || a.BundleID == "com.apple.Automator.RunScript" || a.BundleID == "com.apple.Automator.RunJavaScript"
}

// Script returns the script that a Run AppleScript, Run JavaScript, or Run
// Shell Script action runs, and for a shell script its settings, such as
// " (shell: /bin/bash, pass input: as arguments)". A shell script action
// has had three bundle identifiers, and hand-edited workflows can leave
// it out, so its COMMAND_STRING marks it.
func (a Action) Script() (script, detail string) {
	command, shell := a.Params["COMMAND_STRING"].(string)
	switch {
	case a.BundleID == "com.apple.Automator.RunScript" || a.BundleID == "com.apple.Automator.RunJavaScript":
		script, _ = a.Params["source"].(string)
	case shell:
		script = command
		var parts []string
		if shell, _ := a.Params["shell"].(string); shell != "" {
			parts = append(parts, "shell: "+shell)
		}
		if m, ok := a.Params["inputMethod"].(int64); ok && inputMethods[m] != "" {
			parts = append(parts, "pass input: "+inputMethods[m])
		}
		if len(parts) > 0 {
			detail = " (" + strings.Join(parts, ", ") + ")"
		}
	}
	return script, detail
}
