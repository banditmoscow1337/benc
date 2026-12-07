package conformance_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSanitizers compiles and runs the C and C++ runtime tests under
// AddressSanitizer and UndefinedBehaviorSanitizer.
// Replaces testdata/conformance/native-sanitizers.sh.
func TestSanitizers(t *testing.T) {
	root := repoRoot(t)
	asanEnv := []string{}
	if os.Getenv("ASAN_OPTIONS") == "" {
		// LeakSanitizer cannot inspect processes under some container ptrace policies;
		// ASan memory-safety and UBSan undefined-behaviour checks still run.
		asanEnv = append(asanEnv, "ASAN_OPTIONS=detect_leaks=0")
	}

	t.Run("c", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "gcc")
		scratch := t.TempDir()
		cTest := filepath.Join(scratch, "c-test")
		cHardening := filepath.Join(scratch, "c-hardening")

		runCmd(t, root, asanEnv, "gcc",
			"-std=c17", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c/test.c", "-o", cTest)
		runCmd(t, scratch, asanEnv, cTest)

		runCmd(t, root, asanEnv, "gcc",
			"-std=c17", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c/hardening_test.c", "-o", cHardening)
		runCmd(t, scratch, asanEnv, cHardening)
	})

	t.Run("cpp", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "g++")
		scratch := t.TempDir()
		cppTest := filepath.Join(scratch, "cpp-test")

		runCmd(t, root, asanEnv, "g++",
			"-std=c++20", "-Wall", "-Wextra", "-Werror",
			"-O1", "-g", "-fno-omit-frame-pointer", "-fsanitize=address,undefined",
			"std/c++/test.cpp", "-o", cppTest)
		runCmd(t, scratch, asanEnv, cppTest)
	})
}
