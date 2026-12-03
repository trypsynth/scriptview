// Command osacapture saves what one macOS version's osadecompile and
// osacompile make of a corpus, so that scriptview can be compared with many
// versions without running them. versions.py runs it inside a VM.
//
// Usage:
//
//	osacapture -list list.txt -sources sources.txt -from /host/corpus -to /guest/corpus -out DIR
//
// Each path in the list starts with -from, which is replaced with -to. For
// each compiled script, it writes DIR/decompile/<key>.txt with osadecompile's
// output, or <key>.err. For each source in the -sources list, it writes
// DIR/compile/<key>.scpt, or <key>.err. A key is the first 16 hex digits of
// the SHA-256 of the input file. DIR/version.txt holds sw_vers's output. Files
// already written are skipped, so a run that stops can be started again.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	list    = flag.String("list", "", "list of compiled scripts")
	from    = flag.String("from", "", "prefix of the paths in the list")
	to      = flag.String("to", "", "prefix to put in its place")
	out     = flag.String("out", "", "output folder")
	jobs    = flag.Int("j", runtime.NumCPU(), "parallel jobs")
	sources = flag.String("sources", "", "list of .applescript files to compile")
)

func key(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8]), nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func run(name string, args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.Stdin = &o, &e, nil
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return o.Bytes(), e.Bytes(), err
}

func decompile(src, dir string) {
	k, err := key(src)
	if err != nil {
		return
	}
	txt, bad := filepath.Join(dir, k+".txt"), filepath.Join(dir, k+".err")
	if exists(txt) || exists(bad) {
		return
	}
	o, e, err := run("osadecompile", src)
	if err != nil {
		os.WriteFile(bad, fmt.Appendf(nil, "%s\n%v\n%s", src, err, e), 0o644)
		return
	}
	os.WriteFile(txt, o, 0o644)
}

func compileOne(src, dir string) {
	k, err := key(src)
	if err != nil {
		return
	}
	dst, bad := filepath.Join(dir, k+".scpt"), filepath.Join(dir, k+".err")
	if exists(dst) || exists(bad) {
		return
	}
	_, e, err := run("osacompile", "-o", dst, src)
	if err != nil {
		os.Remove(dst)
		os.WriteFile(bad, fmt.Appendf(nil, "%s\n%v\n%s", src, err, e), 0o644)
	}
}

func each(paths []string, label string, f func(string)) {
	var n atomic.Int64
	ch := make(chan string)
	var wg sync.WaitGroup
	for range *jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range ch {
				f(p)
				if c := n.Add(1); c%1000 == 0 {
					log.Printf("%s: %d/%d", label, c, len(paths))
				}
			}
		}()
	}
	for _, p := range paths {
		ch <- p
	}
	close(ch)
	wg.Wait()
	log.Printf("%s: done, %d files", label, len(paths))
}

func main() {
	flag.Parse()
	if *list == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	dec, com := filepath.Join(*out, "decompile"), filepath.Join(*out, "compile")
	for _, d := range []string{dec, com} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	v, _, _ := run("sw_vers")
	os.WriteFile(filepath.Join(*out, "version.txt"), v, 0o644)

	scripts := readList(*list)
	each(scripts, "decompile", func(p string) {
		b := make([]byte, 7)
		if h, err := os.Open(p); err == nil {
			h.Read(b)
			h.Close()
		}
		if string(b) == "FasdUAS" {
			decompile(p, dec)
		}
	})

	if *sources != "" {
		each(readList(*sources), "compile", func(p string) { compileOne(p, com) })
	}
}

// readList reads a list of paths, with -from replaced by -to.
func readList(name string) []string {
	f, err := os.Open(name)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	var paths []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := sc.Text()
		if p == "" {
			continue
		}
		if *from != "" {
			p = *to + strings.TrimPrefix(p, *from)
		}
		paths = append(paths, p)
	}
	return paths
}
