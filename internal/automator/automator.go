// Package automator reads Automator workflows: the document.wflow property
// list inside a .workflow bundle or an Automator application, and the
// scripts that its actions run.
package automator

import (
	"bytes"
	"errors"

	"github.com/trypsynth/scriptview/internal/plist"
)

// Workflow is an Automator workflow: its kind, its variables, and its
// actions, in order.
type Workflow struct {
	Kind      string // workflowTypeIdentifier, such as com.apple.Automator.servicesMenu
	Variables []Variable
	Actions   []Action
}

// Variable is one of the workflow's variables, which actions refer to by
// UUID.
type Variable struct {
	UUID string
	Kind string // identifier, such as com.apple.Automator.Variable.Path
	Name string // empty for some kinds, such as Current Day
	// Value is the variable's setting: a path, a date format, or a script
	// after its shell; a string or a list of strings. Storage variables
	// have none.
	Value any
}

// Action is one step of a workflow.
type Action struct {
	Name         string         // ActionName, such as Run AppleScript
	BundleID     string         // BundleIdentifier, such as com.apple.Automator.RunScript
	Params       map[string]any // ActionParameters
	Disabled     bool           // turned off, so the workflow skips it
	IgnoresInput bool           // the Ignore Input option
	ShowWhenRun  bool           // the Show This Action When the Workflow Runs option
}

// headerSize is how far into a file IsWorkflow looks for a workflow's
// first keys.
const headerSize = 1024

// IsWorkflow reports whether data looks like a document.wflow file: a
// property list with Automator's keys. Its keys are sorted, so the AM keys
// come first, but some authors take them out.
func IsWorkflow(data []byte) bool {
	head := data[:min(len(data), headerSize)]
	if !bytes.Contains(head, []byte("<plist")) {
		return false
	}
	if bytes.Contains(head, []byte("<key>AMApplicationBuild</key>")) || bytes.Contains(head, []byte("<key>AMDocumentVersion</key>")) {
		return true
	}
	return bytes.Contains(data, []byte("<key>actions</key>")) && bytes.Contains(data, []byte("<key>workflowMetaData</key>"))
}

// Parse reads a document.wflow file.
func Parse(data []byte) (*Workflow, error) {
	v, err := plist.Decode(data)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("not an Automator workflow")
	}
	w := &Workflow{}
	if meta, ok := root["workflowMetaData"].(map[string]any); ok {
		w.Kind, _ = meta["workflowTypeIdentifier"].(string)
	}
	vars, _ := root["variables"].([]any)
	for _, item := range vars {
		v, _ := item.(map[string]any)
		uuid, _ := v["UUID"].(string)
		if uuid == "" {
			continue
		}
		vr := Variable{UUID: uuid, Value: v["value"]}
		vr.Kind, _ = v["identifier"].(string)
		vr.Name, _ = v["name"].(string)
		w.Variables = append(w.Variables, vr)
	}
	list, _ := root["actions"].([]any)
	for _, item := range list {
		outer, _ := item.(map[string]any)
		a, _ := outer["action"].(map[string]any)
		act := Action{}
		act.Name, _ = a["ActionName"].(string)
		act.BundleID, _ = a["BundleIdentifier"].(string)
		act.Params, _ = a["ActionParameters"].(map[string]any)
		act.Disabled, _ = a["Disabled"].(bool)
		act.IgnoresInput, _ = a["IgnoresInput"].(bool)
		act.ShowWhenRun, _ = a["ShowWhenRun"].(bool)
		w.Actions = append(w.Actions, act)
	}
	return w, nil
}
