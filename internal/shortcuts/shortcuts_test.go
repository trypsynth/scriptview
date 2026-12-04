package shortcuts

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The test shortcut has blocks of each kind, script actions, text with
// variables in it, a dictionary in a dictionary, an import question, and
// an action from an app. features-binary.shortcut is it as a binary
// property list, features-xml.shortcut as XML, and features.shortcut
// signed by shortcuts sign on macOS 27, then with the signing certificates
// taken out and the signature zeroed, which scriptview doesn't check.
func TestListing(t *testing.T) {
	want, err := os.ReadFile("testdata/features.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"features.shortcut", "features-binary.shortcut", "features-xml.shortcut"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !IsShortcut(data) {
			t.Errorf("%s: IsShortcut = false", name)
		}
		s, err := Parse(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := s.Listing(); got != string(want) {
			t.Errorf("%s: Listing:\n%s\nwant:\n%s", name, got, want)
		}
	}
}

func TestBadFiles(t *testing.T) {
	signed, err := os.ReadFile("testdata/features.shortcut")
	if err != nil {
		t.Fatal(err)
	}
	encrypted := bytes.Clone(signed)
	encrypted[4] = 1
	if _, err := Parse(encrypted); err == nil || !strings.Contains(err.Error(), "encrypted") {
		t.Errorf("encrypted: err = %v", err)
	}
	for _, n := range []int{4, 12, 300, len(signed) / 2, len(signed) - 1} {
		if _, err := Parse(signed[:n]); err == nil {
			t.Errorf("no error when truncated to %d bytes", n)
		}
	}
	if IsShortcut([]byte("<?xml version=\"1.0\"?><plist><dict/></plist>")) {
		t.Error("IsShortcut takes any property list")
	}
}

// FuzzParse checks that no input makes Parse panic.
func FuzzParse(f *testing.F) {
	for _, name := range []string{"features.shortcut", "features-binary.shortcut"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if s, err := Parse(data); err == nil {
			s.Listing()
		}
	})
}
