//go:build js && wasm

// storeparent is a page's program that installs a child into proc's program
// store, plain and gzipped, runs it from there, and removes it, printing a
// line for each step.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"

	"github.com/0magnet/bottle/proc"
)

func run(key string) string {
	var out bytes.Buffer
	c := &proc.Cmd{Path: "child", Args: []string{"child"}, Store: key, Stdout: &out}
	code, err := c.Run()
	return fmt.Sprintf("code=%d err=%v out=%q", code, err != nil, out.String())
}

func main() {
	child, err := os.ReadFile("/bin/child")
	if err != nil {
		fmt.Println("read:", err)
		return
	}
	n, err := proc.StorePut("plain", bytes.NewReader(child), false)
	fmt.Printf("put plain n=%v err=%v\n", n == int64(len(child)), err)
	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	_, _ = w.Write(child)
	_ = w.Close()
	_, err = proc.StorePut("gz", &gz, true)
	fmt.Printf("put gz err=%v\n", err)
	for _, k := range []string{"plain", "gz", "plain"} {
		fmt.Printf("run %s %s\n", k, run(k))
	}
	ok, err := proc.StoreHas("gz")
	fmt.Printf("has gz=%v err=%v\n", ok, err)
	fmt.Printf("rename err=%v\n", proc.StoreRename("gz", "gz2"))
	fmt.Printf("run renamed %s\n", run("gz2"))
	fmt.Printf("remove err=%v\n", proc.StoreRemove("gz2"))
	ok, _ = proc.StoreHas("gz2")
	fmt.Printf("has gz=%v\n", ok)
	fmt.Printf("run removed %s\n", run("gz2"))
	mountCheck(child)
}

// mountCheck reads the store raw and through a store mount.
func mountCheck(child []byte) {
	r, err := proc.StoreOpen("plain")
	if err != nil {
		fmt.Println("open:", err)
		return
	}
	h := sha256.New()
	_, _ = io.Copy(h, r)
	_ = r.Close()
	want := sha256.Sum256(child)
	fmt.Printf("raw sha matches=%v\n", bytes.Equal(h.Sum(nil), want[:]))
	_, err = proc.StoreOpen("nothing")
	fmt.Printf("open missing err=%v\n", err != nil)
	fmt.Printf("index err=%v\n", proc.StoreIndexSet("kid", &proc.StoreEntry{Key: "plain", URL: "x", Size: int64(len(child)), Wasm: int64(len(child))}))
	fmt.Printf("index ghost err=%v\n", proc.StoreIndexSet("ghost", &proc.StoreEntry{Key: "gone", Wasm: 1}))
	fmt.Printf("mount err=%v\n", proc.StoreMount("/opt/store"))
	ents, err := os.ReadDir("/opt/store")
	var names []string
	for _, e := range ents {
		names = append(names, e.Name())
	}
	fmt.Printf("ls %v err=%v\n", names, err)
	fi, err := os.Stat("/opt/store/kid")
	fmt.Printf("stat size=%v err=%v\n", err == nil && fi.Size() == int64(len(child)), err)
	b, err := os.ReadFile("/opt/store/kid")
	fmt.Printf("read equal=%v err=%v\n", bytes.Equal(b, child), err)
	f, err := os.Open("/opt/store/kid")
	if err == nil {
		head := make([]byte, 4)
		_, _ = io.ReadFull(f, head)
		_ = f.Close()
		fmt.Printf("head=%q\n", head)
	}
	err = os.WriteFile("/opt/store/new", []byte("x"), 0o644)
	fmt.Printf("write refused=%v\n", err != nil)
	key, ok := proc.StoreKeyOf("/opt/store/kid")
	fmt.Printf("keyof=%s %v\n", key, ok)
	_, ok = proc.StoreKeyOf("/bin/child")
	fmt.Printf("keyof outside=%v\n", ok)
	p, err := proc.StorePersist()
	fmt.Printf("persist=%v err=%v\n", p, err)
	_ = proc.StoreRemove("plain")
	_, err = os.Stat("/opt/store/kid")
	fmt.Printf("gone stat err=%v\n", err != nil)
	ents, _ = os.ReadDir("/opt/store")
	fmt.Printf("gone ls=%d\n", len(ents))
}
