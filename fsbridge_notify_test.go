package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// fsbridgeNotifyScript posts a second request while the owner answers the first,
// and wakes the owner for it after it was already served.
const fsbridgeNotifyScript = `
const [REQ, RES, JLEN, BLEN, HEAD] = [0, 1, 2, 4, 32];
const sab = new SharedArrayBuffer(1 << 16);
const ctl = new Int32Array(sab), bytes = new Uint8Array(sab);
let requests = 0, late = false;
fsbridge.debug = (what) => {
	if (what === 'req' && ++requests > 100) { console.log('the owner spins'); process.exit(1); }
};
const post = () => {
	const j = new TextEncoder().encode('{"m":"__ping"}');
	bytes.set(j, HEAD);
	ctl[JLEN] = j.length;
	ctl[BLEN] = 0;
	Atomics.add(ctl, REQ, 1);
};
const notify = Atomics.notify;
Atomics.notify = (a, i, n) => {
	if (i === RES && !late) { late = true; post(); setTimeout(() => notify(ctl, REQ), 20); }
	return notify(a, i);
};
fsbridge.serve(sab);
post();
notify(ctl, REQ);
setTimeout(() => {
	if (requests !== 2) { console.log('handled ' + requests + ' requests, want 2'); process.exit(1); }
	process.exit(0);
}, 200);
`

func TestFSBridgeLateNotify(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	script := filepath.Join(t.TempDir(), "notify.js")
	src := append([]byte("globalThis.jsfs = {constants: {}, getCwd: () => '/'};\nglobalThis.fs = {constants: {}};\n"), FSBridgeJS()...)
	if err := os.WriteFile(script, append(src, fsbridgeNotifyScript...), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, script).CombinedOutput(); err != nil { //nolint:gosec
		t.Fatalf("node: %v\n%s", err, out)
	}
}
