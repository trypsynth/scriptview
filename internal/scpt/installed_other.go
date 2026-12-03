//go:build !darwin

package scpt

// installedDict returns nil: only a Mac has installed applications to read.
func installedDict(name string) *dict { return nil }

// installedBundle returns "": only a Mac has installed applications to read.
func installedBundle(id string) string { return "" }
