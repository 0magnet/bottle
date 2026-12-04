//go:build js && wasm

// storeparent is a page's program that installs a child into proc's program
// store, plain and gzipped, runs it from there, and removes it, printing a
// line for each step.
package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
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
}
