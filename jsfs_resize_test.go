package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// jsfsResizeScript writes, cuts and grows a file at random and compares it with
// a plain array, then times appends to a large file.
const jsfsResizeScript = `
const fs = jsfs.sync, C = fsConstants();
function fsConstants() { return globalThis.fs.constants; }
function same(a, b, what) {
	if (a.length !== b.length) throw new Error(what + ': length ' + a.length + ' want ' + b.length);
	for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) throw new Error(what + ': byte ' + i + ' is ' + a[i] + ' want ' + b[i]);
}
let seed = 7;
const rnd = (n) => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed % n; };
const shared = new Uint8Array(1000).fill(9);
jsfs.writeFile('/f', shared.subarray(100, 200)); // room behind it belongs to the caller
const fd = fs.open('/f', C.O_RDWR, 0o644);
let want = Array.from(shared.subarray(100, 200));
for (let i = 0; i < 3000; i++) {
	if (rnd(4) === 0) {
		const n = rnd(5000);
		fs.ftruncate(fd, n);
		while (want.length < n) want.push(0);
		want.length = n;
	} else {
		const b = new Uint8Array(rnd(300)).fill(1 + rnd(250)), at = rnd(want.length + 200);
		fs.write(fd, b, 0, b.length, at);
		if (b.length) { while (want.length < at + b.length) want.push(0); b.forEach((v, k) => { want[at + k] = v; }); }
	}
	if (fs.fstat(fd).size !== want.length) throw new Error('size after step ' + i);
	if (i % 50 === 0) same(jsfs.readFile('/f'), want, 'step ' + i);
}
same(jsfs.readFile('/f'), want, 'end');
if (jsfs.readFile('/f').buffer.byteLength !== want.length) throw new Error('readFile shows spare room');
if (shared.some((v) => v !== 9)) throw new Error('wrote into the buffer of the caller');
const big = fs.open('/big', C.O_RDWR | C.O_CREAT, 0o644), chunk = new Uint8Array(32768).fill(5);
const t0 = performance.now();
for (let i = 0; i < 2048; i++) fs.write(big, chunk, 0, chunk.length, null);
console.log('64 MiB in 32 KiB writes: ' + Math.round(performance.now() - t0) + ' ms');
if (fs.fstat(big).size !== 2048 * 32768) throw new Error('big size');
process.stdout?.write?.('');
`

func TestJSFSResize(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := filepath.Join(t.TempDir(), "resize.js")
	if err := os.WriteFile(script, append(append([]byte{}, JSFS()...), jsfsResizeScript...), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, script).CombinedOutput() //nolint:gosec
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Logf("%s", out)
}
