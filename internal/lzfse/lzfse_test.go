package lzfse

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

// inputs builds the data that the files in testdata compress:
// compression_tool -encode -a lzfse made each one on macOS 27. text and
// noise, which hardly compresses, make LZFSE blocks (bvx2), and short an
// LZVN block (bvxn).
func inputs() map[string][]byte {
	var text bytes.Buffer
	for i := range 3000 {
		fmt.Fprintf(&text, "line %d: tell application \"Finder\" to get name of item %d\n", i, i*i%997)
	}
	var noise []byte
	sum := sha256.Sum256(nil)
	for len(noise) < 20000 {
		sum = sha256.Sum256(sum[:])
		noise = append(noise, sum[:]...)
	}
	return map[string][]byte{
		"text":  text.Bytes(),
		"short": text.Bytes()[:600],
		"noise": noise,
	}
}

func TestDecode(t *testing.T) {
	for name, want := range inputs() {
		src, err := os.ReadFile("testdata/" + name + ".lzfse")
		if err != nil {
			t.Fatal(err)
		}
		if !IsLZFSE(src) {
			t.Errorf("%s: IsLZFSE = false", name)
		}
		got, err := Decode(src, 0)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: got %d bytes, want %d", name, len(got), len(want))
		}
		if _, err := Decode(src, len(want)-1); err == nil {
			t.Errorf("%s: no error over the limit", name)
		}
		for _, n := range []int{0, 3, len(src) / 2, len(src) - 1} {
			if _, err := Decode(src[:n], 0); err == nil {
				t.Errorf("%s: no error when truncated to %d bytes", name, n)
			}
		}
	}
}

// TestRaw reads a stream of raw blocks (bvx-), which compression_tool
// writes only for larger data that doesn't compress, after an LZVN block.
func TestRaw(t *testing.T) {
	short, err := os.ReadFile("testdata/short.lzfse")
	if err != nil {
		t.Fatal(err)
	}
	src := append([]byte("bvx-\x05\x00\x00\x00hello"), short[:len(short)-4]...) // without its bvx$
	src = append(src, "bvx-\x00\x00\x00\x00bvx-\x01\x00\x00\x00!bvx$"...)
	got, err := Decode(src, 0)
	want := "hello" + string(inputs()["short"]) + "!"
	if err != nil || string(got) != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
}

// FuzzDecode checks that no input makes Decode panic.
func FuzzDecode(f *testing.F) {
	for name := range inputs() {
		src, err := os.ReadFile("testdata/" + name + ".lzfse")
		if err != nil {
			f.Fatal(err)
		}
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		Decode(src, 1<<20)
	})
}
