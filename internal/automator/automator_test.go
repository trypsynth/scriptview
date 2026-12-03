package automator

import (
	"os"
	"testing"
)

// TestListing reads a workflow with every kind of script action, text that
// XML escapes, and a control character, which Automator writes raw.
func TestListing(t *testing.T) {
	data, err := os.ReadFile("testdata/document.wflow")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/document.txt")
	if err != nil {
		t.Fatal(err)
	}
	if !IsWorkflow(data) {
		t.Fatal("IsWorkflow = false")
	}
	w, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := w.Listing(); got != string(want) {
		t.Errorf("Listing:\n%s\nwant:\n%s", got, want)
	}
}

func TestIsWorkflow(t *testing.T) {
	const head = `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict>`
	for _, c := range []struct {
		data string
		want bool
	}{
		{head + `<key>AMApplicationBuild</key><string>523</string></dict></plist>`, true},
		{head + `<key>actions</key><array/><key>workflowMetaData</key><dict/></dict></plist>`, true}, // the AM keys taken out
		{head + `<key>CFBundleName</key><string>x</string></dict></plist>`, false},
		{`<key>AMApplicationBuild</key>`, false},
		{"FasdUAS 1.101.10", false},
	} {
		if got := IsWorkflow([]byte(c.data)); got != c.want {
			t.Errorf("IsWorkflow(%.60q) = %v", c.data, got)
		}
	}
}

// TestHandEdited reads values that Automator never writes but hand-edited
// workflows hold, and a workflow with no actions.
func TestHandEdited(t *testing.T) {
	w, err := Parse([]byte(`<?xml version="1.0"?><plist version="1.0"><dict>
<key>AMApplicationVersion</key><integer>2.10</integer>
<key>actions</key><array><dict><key>action</key><dict>
<key>ActionName</key><string>Run AppleScript</string>
<key>BundleIdentifier</key><string>com.apple.Automator.RunScript</string>
<key>ActionParameters</key><dict><key>source</key><string>beep 2&#13;
</string></dict></dict></dict></array>
<key>workflowMetaData</key><dict><key>workflowTypeIdentifier</key><string>com.apple.Automator.application</string></dict>
</dict></plist>`))
	if err != nil {
		t.Fatal(err)
	}
	const want = "-- Automator Application\n\n-- 1. Run AppleScript\nbeep 2\n"
	if got := w.Listing(); got != want {
		t.Errorf("Listing = %q, want %q", got, want)
	}
	if w, err := Parse([]byte(`<plist><dict/></plist>`)); err != nil || w.Listing() != "-- Automator Workflow\n\n" {
		t.Errorf("empty workflow: %v, %q", err, w.Listing())
	}
	if _, err := Parse([]byte(`<plist><dict><key>a</key><string><%= x %></string></dict></plist>`)); err == nil {
		t.Error("a template parsed")
	}
}
