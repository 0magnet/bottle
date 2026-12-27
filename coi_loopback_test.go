package bottle

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// coiLoopbackScript gives the worker one fetch event per address and tells
// which ones it answers.
const coiLoopbackScript = `
const answered = (url) => {
	let taken = false;
	listeners.fetch({request: {url, cache: 'default', mode: 'cors'}, respondWith: () => { taken = true; }});
	return taken;
};
const got = ['https://example.com/a.js', 'https://cdn.example.com/b.js', 'http://127.0.0.1:18080/v1',
	'http://localhost:80/', 'http://[::1]:9/', 'http://127.0.0.1.example.com/'].map(answered).join(' ');
if (got !== 'true true false false false true') { console.log('answered: ' + got); process.exit(1); }
process.exit(0);
`

func TestCOILeavesLoopbackToThePage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	script := filepath.Join(t.TempDir(), "coi.js")
	src := append([]byte("const listeners = {};\nglobalThis.self = {location: new URL('https://example.com/coi-sw.js'), addEventListener: (name, f) => { listeners[name] = f; }};\nglobalThis.fetch = () => new Promise(() => {});\n"), COISWJS()...)
	if err := os.WriteFile(script, append(src, coiLoopbackScript...), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, script).CombinedOutput(); err != nil { //nolint:gosec
		t.Fatalf("node: %v\n%s", err, out)
	}
}
