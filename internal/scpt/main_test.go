package scpt

import (
	"os"
	"testing"
)

// TestMain imitates macOS 26, whose osadecompile wrote the expected output,
// so the tests give the same results on every system.
func TestMain(m *testing.M) {
	if err := SetMacOS(26); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
