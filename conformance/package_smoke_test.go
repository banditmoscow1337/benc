package conformance_test

import (
	"path/filepath"
	"runtime"
	"testing"
)

// TestPackageSmoke verifies clean package installation and consumer usage for
// Python and JavaScript/TypeScript runtimes.
// Replaces testdata/conformance/package-smoke.sh.
func TestPackageSmoke(t *testing.T) {
	root := repoRoot(t)

	t.Run("python", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "python3")
		scratch := t.TempDir()
		venvDir := filepath.Join(scratch, "venv")
		runCmd(t, root, nil, "python3", "-m", "venv", venvDir)

		venvPy := filepath.Join(venvDir, "bin", "python")
		if runtime.GOOS == "windows" {
			venvPy = filepath.Join(venvDir, "Scripts", "python.exe")
		}
		runCmd(t, scratch, nil, venvPy, "-m", "pip", "install", filepath.Join(root, "std", "python"))
		runCmd(t, scratch, nil, venvPy, "-c", `
import bstd
data = bytearray(bstd.size_string("A\0B"))
assert bstd.marshal_string(0, data, "A\0B") == len(data)
assert bstd.unmarshal_string(0, data) == (len(data), "A\0B")
`)
	})

	t.Run("javascript", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "npm", "node", "npx")
		scratch := t.TempDir()
		runCmd(t, root, nil, "npm", "pack", filepath.Join(root, "std", "javascript"), "--pack-destination", scratch, "--silent")

		tarballs, err := filepath.Glob(filepath.Join(scratch, "*.tgz"))
		if err != nil || len(tarballs) == 0 {
			t.Fatalf("npm pack produced no tarball in %s (err=%v)", scratch, err)
		}

		appDir := filepath.Join(scratch, "app")
		writeFile(t, filepath.Join(appDir, "consumer.ts"), `import { Time, sizeUint } from '@banditmoscow1337/benc';
const instant: Time = new Time(1n);
const size: number = sizeUint(instant.unixNano);
if (size < 1) throw Error('invalid size');
`)
		runCmd(t, scratch, nil, "npm", "install", "--prefix", appDir, tarballs[0], "--ignore-scripts", "--silent")
		runCmd(t, appDir, nil, "node", "-e", `
const b = require("@banditmoscow1337/benc");
const data = new Uint8Array(b.sizeString("A\0B"));
if (b.marshalString(0, data, "A\0B") !== data.length ||
    b.unmarshalString(0, data)[1] !== "A\0B") throw Error("installed runtime mismatch");
`)
		runCmd(t, appDir, nil, "npx", "--yes", "--package", "typescript@5.9.3", "tsc",
			"--strict", "--noEmit", "--target", "es2020", "--module", "nodenext", "--moduleResolution", "nodenext", "consumer.ts")
	})
}
