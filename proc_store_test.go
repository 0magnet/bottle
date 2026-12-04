package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// procStoreScript runs storeparent as a page runs its own program, with the
// child it installs written to jsfs.
const procStoreScript = `
jsfs.writeFile('/bin/child', CHILD);
(async () => {
	const go = new Go();
	go.argv = ['storeparent'];
	const resume = go._resume.bind(go);
	go._resume = () => { if (!go.exited) { resume(); return; } for (const h of go._scheduledTimeouts.values()) clearTimeout(h); go._scheduledTimeouts.clear(); };
	await go.run(await WebAssembly.instantiate(PARENT, go.importObject).then((r) => r.instance));
})().catch((e) => { console.log('FAIL ' + (e.stack || e)); });
`

// The program store keeps a program outside jsfs, plain or gzipped, runs it
// by key with its module compiled once, and forgets it when removed.
func TestProcStore(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	build := func(name string) string {
		out := filepath.Join(dir, name+".wasm")
		cmd := exec.Command("go", "build", "-o", out, "./testdata/"+name) //nolint:gosec // a fixed package of this repo
		cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", name, err, b)
		}
		return out
	}
	child, parent := build("ttychild"), build("storeparent")
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	wasmExec, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js")) //nolint:gosec // the toolchain's own loader
	if err != nil {
		t.Skip("no wasm_exec.js in this GOROOT:", err)
	}
	var s []byte
	for _, part := range [][]byte{[]byte(procTTYPrelude), JSFS(), wasmExec, ProcJS(), []byte(procStoreScript)} {
		s = append(append(s, part...), '\n')
	}
	script := filepath.Join(dir, "store.js")
	if err := os.WriteFile(script, s, 0o600); err != nil { //nolint:gosec // a file in the test's temp dir
		t.Fatal(err)
	}
	cmd := exec.Command(node, script) //nolint:gosec // the script this test wrote
	cmd.Env = append(os.Environ(), "CHILD_WASM="+child, "PARENT_WASM="+parent)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	want := []string{
		`put plain n=true err=<nil>`,
		`put gz err=<nil>`,
		`run plain code=2 err=false out="no tty\n"`,
		`run gz code=2 err=false out="no tty\n"`,
		`run plain code=2 err=false out="no tty\n"`,
		`has gz=true err=<nil>`,
		`rename err=<nil>`,
		`run renamed code=2 err=false out="no tty\n"`,
		`remove err=<nil>`,
		`has gz=false`,
		`raw sha matches=true`,
		`open missing err=true`,
		`index err=<nil>`,
		`mount err=<nil>`,
		`ls [kid] err=<nil>`,
		`stat size=true err=<nil>`,
		`read equal=true err=<nil>`,
		`head="\x00asm"`,
		`write refused=true`,
		`keyof=plain true`,
		`keyof outside=false`,
		`persist=false err=<nil>`,
		`gone stat err=true`,
		`gone ls=0`,
	}
	got := string(out)
	for _, w := range want {
		if !strings.Contains(got, w+"\n") {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
	if !strings.Contains(got, "run removed code=") || strings.Contains(got, `run removed code=2 err=false out="no tty\n"`) {
		t.Errorf("a removed program still ran:\n%s", got)
	}
}
