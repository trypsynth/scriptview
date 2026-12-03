package scpt

import "testing"

// TestInstalledDict reads Finder's dictionary from the Mac, as for an
// application whose dictionary scriptview doesn't carry.
func TestInstalledDict(t *testing.T) {
	d := installedDict("Finder")
	if d == nil {
		t.Fatal("no dictionary for Finder")
	}
	if got := d.classes["cfol"]; got != "folder" {
		t.Errorf("class cfol = %q, want folder", got)
	}
	if got := d.events[normalizeCode("aevtodoc")]; got != "open" {
		t.Errorf("event aevtodoc = %q, want open", got)
	}
	if installedDict("No Such App 1234") != nil {
		t.Error("dictionary for an app that isn't installed")
	}
	if got := installedBundle("com.apple.finder"); got != "Finder" {
		t.Errorf("installedBundle(com.apple.finder) = %q, want Finder", got)
	}
}
