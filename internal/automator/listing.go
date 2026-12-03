package automator

import (
	"cmp"
	"fmt"
	"strings"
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

// Listing prints the workflow: a comment line for each action, in order,
// and under each script action its script.
func (w *Workflow) Listing() string {
	var b strings.Builder
	kind := kindNames[strings.ToLower(w.Kind)]
	if kind == "" {
		kind = "Workflow"
	}
	fmt.Fprintf(&b, "-- Automator %s\n\n", kind)
	prevScript := false
	for i, a := range w.Actions {
		script, detail := a.Script()
		script = strings.TrimRight(strings.ReplaceAll(script, "\r\n", "\n"), "\n")
		name := cmp.Or(a.Name, a.BundleID, "(unnamed action)")
		if prevScript || script != "" && i > 0 {
			b.WriteString("\n") // a blank line around each script
		}
		fmt.Fprintf(&b, "-- %d. %s%s\n", i+1, name, detail)
		if script != "" {
			b.WriteString(script + "\n")
		}
		prevScript = script != ""
	}
	return b.String()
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
