package scpt

import "testing"

func TestQuoteASLineEndings(t *testing.T) {
	defer SetMacOS(26) // TestMain's version
	for _, tc := range []struct {
		macOS    int
		in, want string
	}{
		// scriptview's own output keeps a CR LF exact with \r.
		{0, "a\r\nb", "\"a\\r\nb\""},
		{0, "a\rb", "\"a\nb\""},
		{0, `x\"y`, `"x\\\"y"`},
		// osadecompile prints CR LF as two line breaks.
		{26, "a\r\nb", "\"a\n\nb\""},
	} {
		if tc.macOS == 0 {
			SetBest()
		} else if err := SetMacOS(tc.macOS); err != nil {
			t.Fatal(err)
		}
		if got := quoteAS(tc.in); got != tc.want {
			t.Errorf("macOS %d: quoteAS(%q) = %q, want %q", tc.macOS, tc.in, got, tc.want)
		}
	}
}
