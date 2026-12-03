// Package automator reads Automator workflows: the document.wflow property
// list inside a .workflow bundle or an Automator application, and the
// scripts that its actions run.
package automator

import (
	"bytes"
	"errors"
)

// Workflow is an Automator workflow: its kind and its actions, in order.
type Workflow struct {
	Kind    string // workflowTypeIdentifier, such as com.apple.Automator.servicesMenu
	Actions []Action
}

// Action is one step of a workflow.
type Action struct {
	Name     string         // ActionName, such as Run AppleScript
	BundleID string         // BundleIdentifier, such as com.apple.Automator.RunScript
	Params   map[string]any // ActionParameters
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
	v, err := decodePlist(data)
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
	list, _ := root["actions"].([]any)
	for _, item := range list {
		outer, _ := item.(map[string]any)
		a, _ := outer["action"].(map[string]any)
		act := Action{}
		act.Name, _ = a["ActionName"].(string)
		act.BundleID, _ = a["BundleIdentifier"].(string)
		act.Params, _ = a["ActionParameters"].(map[string]any)
		w.Actions = append(w.Actions, act)
	}
	return w, nil
}
