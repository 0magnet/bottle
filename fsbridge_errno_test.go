package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fsbridgeErrnoScript fails calls in every way an owner can, across the
// MessagePort bridge, and prints the code each one reaches the client with.
const fsbridgeErrnoScript = `
const owner = {
	constants: {},
	stat(p, cb) { cb(new Error('boom')); },
	lstat(p, cb) { cb(Object.assign(new Error('odd'), { code: 'ERR_ODD' })); },
	open(p, f, m, cb) { cb(Object.assign(new Error('no such file'), { code: 'ENOENT' })); },
	readdir(p, cb) { throw new TypeError('bad argument'); },
	readlink(p, cb) { cb(new Error('ENOTDIR: not a directory')); },
};
const ch = new MessageChannel();
fsbridge.serveAsync(ch.port1, { fs: owner, jsfs: { getCwd: () => '/' }, process: {} });
(async () => {
	const c = await fsbridge.clientAsync(ch.port2, {});
	const code = (m, args) => new Promise((res) => c[m](...args, (err) => res(m + '=' + (err ? err.code : 'ok'))));
	const out = [];
	out.push(await code('stat', ['/a']));
	out.push(await code('lstat', ['/a']));
	out.push(await code('open', ['/a', 0, 0]));
	out.push(await code('readdir', ['/a']));
	out.push(await code('readlink', ['/a']));
	out.push(await code('chown', ['/a', 0, 0]));
	console.log(out.join(' '));
	process.exit(0);
})();
`

// TestFSBridgeErrno checks that every error a client gets carries an errno
// Go knows: syscall's mapJSError panics on any other code, or on none.
func TestFSBridgeErrno(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	script := filepath.Join(t.TempDir(), "errno.js")
	if err := os.WriteFile(script, append(append([]byte{}, FSBridgeJS()...), fsbridgeErrnoScript...), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, script).CombinedOutput() //nolint:gosec
	if err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
	got := strings.TrimSpace(string(out))
	want := "stat=EIO lstat=EIO open=ENOENT readdir=EIO readlink=ENOTDIR chown=ENOSYS"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
