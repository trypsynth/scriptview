// Command hfsextract copies files out of classic Mac disk images, for the
// test corpora: the data forks of files of some types, such as STAK for
// HyperCard stacks, and the scpt resources of every file, which are compiled
// AppleScripts.
//
// Usage:
//
//	hfsextract -out DIR [-types STAK,MDOC] [-stacks] [-scpt] [-apps] image...
//
// Each file goes in DIR/files, named by the first 12 hex digits of its SHA-1
// hash, which removes duplicates. With -stacks, it copies every file whose
// data fork starts like a HyperCard stack's, whatever its type, since some
// stacks have lost theirs. With -apps, it also copies the data forks
// of applications that start with a SuperCard project's header, which are
// SuperCard standalones. For each file it finds, it prints a line of JSON
// with the image, the path, the type, and the creator, which goes in the
// corpus's index.
package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/trypsynth/scriptview/internal/classic"
	"github.com/trypsynth/scriptview/internal/hfs"
	"github.com/trypsynth/scriptview/internal/hypercard"
	"github.com/trypsynth/scriptview/internal/supercard"
)

func main() {
	out := flag.String("out", "", "the corpus folder")
	types := flag.String("types", "", "comma-separated file types whose data forks to copy")
	scpt := flag.Bool("scpt", false, "copy every scpt resource")
	apps := flag.Bool("apps", false, "copy SuperCard standalones")
	stacks := flag.Bool("stacks", false, "copy every file that starts like a stack")
	flag.Parse()
	if *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := os.MkdirAll(filepath.Join(*out, "files"), 0o755); err != nil {
		fail(err)
	}
	want := map[string]bool{}
	for _, t := range strings.Split(*types, ",") {
		if t != "" {
			want[t] = true
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	for _, image := range flag.Args() {
		f, err := os.Open(image)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		st, _ := f.Stat()
		vols, err := hfs.Open(f, st.Size())
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", image, err)
		}
		for _, v := range vols {
			for _, file := range v.Files(nil) {
				save := func(b []byte, what string) {
					sum := sha1.Sum(b)
					name := hex.EncodeToString(sum[:])[:12]
					p := filepath.Join(*out, "files", name)
					if _, err := os.Stat(p); err != nil {
						if err := os.WriteFile(p, b, 0o644); err != nil {
							fail(err)
						}
					}
					enc.Encode(map[string]string{"sha": name, "image": filepath.Base(image), "path": strings.Join(file.Path, ":"),
						"type": file.Type, "creator": file.Creator, "what": what})
				}
				if want[file.Type] || *apps && file.Type == "APPL" && file.DataSize() >= 0x400 || *stacks && file.DataSize() >= 0x400 {
					b, err := v.ReadData(file)
					if err == nil && len(b) > 0 && (want[file.Type] || *apps && supercard.IsProject(b) || *stacks && hypercard.IsStack(b)) {
						save(b, "data")
					}
				}
				if *scpt && file.RsrcSize() > 0 {
					rsrc, err := v.ReadRsrc(file)
					if err != nil {
						continue
					}
					for id, b := range classic.Resources(rsrc, "scpt") {
						if len(b) > 0 {
							save(b, fmt.Sprintf("scpt %d", id))
						}
					}
				}
			}
		}
		f.Close()
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
