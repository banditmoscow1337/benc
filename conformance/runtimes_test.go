package conformance_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRuntimes executes each language runtime's unit tests and package builds.
// Replaces testdata/conformance/runtime-tests.sh and native-packages.sh.
func TestRuntimes(t *testing.T) {
	root := repoRoot(t)

	t.Run("go", func(t *testing.T) {
		t.Parallel()
		goBin := goBinary(t)
		runCmd(t, root, nil, goBin, "test", "./std/golang/...")
	})

	t.Run("c", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "cmake", "ctest")
		scratch := t.TempDir()
		buildDir := filepath.Join(scratch, "c-build")
		installDir := filepath.Join(scratch, "c-install")
		runCmd(t, root, nil, "cmake", "-S", "std/c", "-B", buildDir)
		runCmd(t, root, nil, "cmake", "--build", buildDir)
		runCmd(t, root, nil, "ctest", "--test-dir", buildDir, "--output-on-failure")
		runCmd(t, root, nil, "cmake", "--install", buildDir, "--prefix", installDir)
		assertNonEmptyFile(t, filepath.Join(installDir, "include", "benc", "benc.h"))
	})

	t.Run("cpp", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "cmake", "ctest")
		scratch := t.TempDir()
		buildDir := filepath.Join(scratch, "cpp-build")
		installDir := filepath.Join(scratch, "cpp-install")
		runCmd(t, root, nil, "cmake", "-S", "std/c++", "-B", buildDir)
		runCmd(t, root, nil, "cmake", "--build", buildDir)
		runCmd(t, root, nil, "ctest", "--test-dir", buildDir, "--output-on-failure")
		runCmd(t, root, nil, "cmake", "--install", buildDir, "--prefix", installDir)
		assertNonEmptyFile(t, filepath.Join(installDir, "include", "benc", "std.hpp"))
	})

	t.Run("python", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "python3")
		runCmd(t, root, nil, "python3", "-m", "unittest", "discover", "-s", "std/python", "-p", "*test.py")
	})

	t.Run("javascript", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "npm", "node")
		runCmd(t, root, nil, "npm", "--prefix", "std/javascript", "test")
	})

	t.Run("java", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "mvn")
		runCmd(t, root, nil, "mvn", "-B", "-f", "std/java/pom.xml", "test", "package")
	})

	t.Run("rust", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "cargo")
		runCmd(t, root, nil, "cargo", "test", "--locked", "--manifest-path", "std/rust/Cargo.toml")
		runCmd(t, filepath.Join(root, "std", "rust"), nil, "cargo", "package", "--locked", "--allow-dirty")
	})

	t.Run("kotlin", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "gradle")
		runCmd(t, root, gradleJavaEnv(), "gradle", "-p", "std/kotlin", "test", "jar", "--no-daemon")
	})

	t.Run("csharp", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "dotnet")
		runCmd(t, root, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "test", filepath.Join("std", "c#", "benc.sln"))
		runCmd(t, root, nil, "dotnet", "pack", filepath.Join("std", "c#", "benc", "benc.csproj"), "--configuration", "Release")
	})

	t.Run("swift", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "swift")
		runCmd(t, root, nil, "swift", "test", "--package-path", "std/swift")
		runCmd(t, root, nil, "swift", "build", "--package-path", "std/swift", "--configuration", "release")
	})

	t.Run("scala", func(t *testing.T) {
		t.Parallel()
		requireTools(t, "sbt")
		runCmd(t, filepath.Join(root, "std", "scala"), nil, "sbt", "test", "package")
	})
}

func assertNonEmptyFile(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("expected installed file %s: %v", path, err)
	}
	if info.Size() == 0 {
		t.Fatalf("installed file %s is empty", path)
	}
}
