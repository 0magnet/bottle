package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// procTreeScript keeps a blob in the store with a program and a text file at
// offsets inside it, mounts it as a tree, reads and runs from it, and
// unmounts it.
const procTreeScript = `
(async () => {
	const say = (s) => console.log(s);
	const pad = new Uint8Array(100);
	const text = new TextEncoder().encode('hello tree\n');
	await proc.storePut('pkg:t', [pad, CHILD, text], false);
	const entries = [
		{ p: 'bin', t: 'd', m: 0o755 },
		{ p: 'bin/kid', t: 'f', m: 0o755, s: CHILD.length, o: 100, x: true },
		{ p: 'share/readme', t: 'f', m: 0o644, s: text.length, o: 100 + CHILD.length },
		{ p: 'share/link', t: 'l', m: 0o777, l: 'readme' },
	];
	proc.storeTreeMount('/pkg', 'pkg:t', JSON.stringify(entries));
	const call = (name, ...a) => new Promise((res) => globalThis.fs[name](...a, (err, v) => res({ err, v })));
	say('ls / ' + JSON.stringify((await call('readdir', '/pkg')).v));
	say('ls share ' + JSON.stringify((await call('readdir', '/pkg/share')).v));
	const st = await call('stat', '/pkg/bin/kid');
	say('stat size=' + (st.v && st.v.size === CHILD.length) + ' exec=' + !!(st.v && (st.v.mode & 0o111)));
	say('read=' + JSON.stringify(new TextDecoder().decode(await jsfs.readFileAsync('/pkg/share/link'))));
	const w = await call('open', '/pkg/share/readme', 1, 0o644);
	say('write refused=' + !!(w.err && w.err.code === 'EROFS'));
	let out = '';
	const h = proc.spawn({ argv: ['kid'], path: '/pkg/bin/kid', stdout: (b) => { out += new TextDecoder().decode(b); } });
	say('run code=' + (await h.exited) + ' out=' + JSON.stringify(out));
	say('unmount=' + proc.storeTreeUnmount('/pkg'));
	say('gone stat err=' + !!(await call('stat', '/pkg/bin/kid')).err);
	let gone = '';
	const g = proc.spawn({ argv: ['kid'], path: '/pkg/bin/kid', stderr: (b) => { gone += new TextDecoder().decode(b); } });
	say('gone run code=' + (await g.exited));
})().catch((e) => { console.log('FAIL ' + (e.stack || e)); });
`

// A tar kept in the store shows as a read-only tree, its files read from the
// stored bytes and its program run by path, until it is unmounted.
func TestProcStoreTree(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	child := filepath.Join(dir, "ttychild.wasm")
	cmd := exec.Command("go", "build", "-o", child, "./testdata/ttychild") //nolint:gosec // a fixed package of this repo
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, b)
	}
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	wasmExec, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js")) //nolint:gosec // the toolchain's own loader
	if err != nil {
		t.Skip("no wasm_exec.js in this GOROOT:", err)
	}
	var s []byte
	for _, part := range [][]byte{[]byte(procTTYPrelude), JSFS(), wasmExec, ProcJS(), []byte(procTreeScript)} {
		s = append(append(s, part...), '\n')
	}
	script := filepath.Join(dir, "tree.js")
	if err := os.WriteFile(script, s, 0o600); err != nil { //nolint:gosec // a file in the test's temp dir
		t.Fatal(err)
	}
	run := exec.Command(node, script) //nolint:gosec // the script this test wrote
	run.Env = append(os.Environ(), "CHILD_WASM="+child)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	got := string(out)
	for _, w := range []string{
		`ls / ["bin","share"]`,
		`ls share ["link","readme"]`,
		`stat size=true exec=true`,
		`read="hello tree\n"`,
		`write refused=true`,
		`run code=2 out="no tty\n"`,
		`unmount=true`,
		`gone stat err=true`,
		`gone run code=127`,
	} {
		if !strings.Contains(got, w+"\n") {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
}
