// Package shortcuts reads shortcuts from Apple's Shortcuts app, and from
// Workflow, the app it grew from: the actions of each, their settings, and
// the scripts of its Run AppleScript, Run JavaScript for Mac Automation,
// and Run Shell Script actions.
//
// A shortcut is a property list with its actions in WFWorkflowActions.
// Shortcuts saves it as a binary property list, and since iOS 15 and macOS
// 12 it signs a shared shortcut: the property list, named Shortcut.wflow,
// goes in an Apple Archive, compressed with LZFSE, in an Apple Encrypted
// Archive that isn't encrypted. Some people keep shortcuts as XML
// property lists, which Shortcuts reads too.
package shortcuts

import (
	"bytes"
	"errors"

	"github.com/trypsynth/scriptview/internal/plist"
)

// Shortcut is a shortcut's actions, in order, and the questions it asks
// when someone adds it.
type Shortcut struct {
	Actions   []Action
	Questions []Question
}

// Action is one step of a shortcut.
type Action struct {
	ID     string         // WFWorkflowActionIdentifier, such as is.workflow.actions.gettext
	Params map[string]any // WFWorkflowActionParameters
}

// Question is an import question: a setting that Shortcuts asks for when
// someone adds the shortcut, such as an API key.
type Question struct {
	Action  int    // the index of the action it sets
	Key     string // the setting
	Text    string // the question
	Default any
}

// IsShortcut reports whether data looks like a shortcut: a signed one, or
// a property list with a shortcut's actions. An XML one can start with a
// long comment.
func IsShortcut(data []byte) bool {
	if bytes.HasPrefix(data, []byte("AEA1")) {
		return true
	}
	xml := bytes.HasPrefix(bytes.TrimLeft(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), " \t\r\n"), []byte("<")) &&
		bytes.Contains(data, []byte("<plist"))
	if bytes.HasPrefix(data, []byte("bplist00")) || xml {
		return bytes.Contains(data, []byte("WFWorkflowActions"))
	}
	return false
}

// Parse reads a shortcut.
func Parse(data []byte) (*Shortcut, error) {
	if bytes.HasPrefix(data, []byte("AEA1")) {
		archive, err := unwrapAEA(data)
		if err != nil {
			return nil, err
		}
		if data, err = archiveFile(archive, "Shortcut.wflow"); err != nil {
			return nil, err
		}
	}
	v, err := plist.Decode(data)
	if err != nil {
		return nil, err
	}
	root, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("not a shortcut")
	}
	list, ok := root["WFWorkflowActions"].([]any)
	if !ok {
		return nil, errors.New("not a shortcut")
	}
	s := &Shortcut{}
	for _, item := range list {
		a, _ := item.(map[string]any)
		act := Action{}
		act.ID, _ = a["WFWorkflowActionIdentifier"].(string)
		act.Params, _ = a["WFWorkflowActionParameters"].(map[string]any)
		s.Actions = append(s.Actions, act)
	}
	qs, _ := root["WFWorkflowImportQuestions"].([]any)
	for _, item := range qs {
		q, _ := item.(map[string]any)
		if q == nil {
			continue
		}
		question := Question{Action: -1, Default: q["DefaultValue"]}
		if n, ok := q["ActionIndex"].(int64); ok {
			question.Action = int(n)
		}
		question.Key, _ = q["ParameterKey"].(string)
		question.Text, _ = q["Text"].(string)
		s.Questions = append(s.Questions, question)
	}
	return s, nil
}
