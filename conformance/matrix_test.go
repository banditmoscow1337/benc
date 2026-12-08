package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var allLanguages = []string{
	"go", "c", "cpp", "js", "ts", "py", "rs", "java", "kt", "cs", "swift", "scala",
}

func generatedSourceExt(lang string) string {
	switch lang {
	case "c":
		return "h"
	case "cpp":
		return "hpp"
	case "ts":
		return "d.ts"
	default:
		return lang
	}
}

func generatedFilesMap(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "model_benc*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("generator produced no files")
	}
	files := make(map[string][]byte, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(p)] = data
	}
	return files
}

// TestSourceASTParity verifies in pure Go (no external compilers required) that
// all 12 source parsers produce the same canonical Go AST and that generating
// all 12 targets is repeatable and byte-for-byte deterministic.
func TestSourceASTParity(t *testing.T) {
	root := repoRoot(t)
	fixtureDir := t.TempDir()
	origModel := filepath.Join(fixtureDir, "model.go")
	copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), origModel)

	baseCtx := parseSource(t, origModel)
	wantSig := signature(baseCtx)
	generateAllTargets(t, baseCtx)

	for _, srcLang := range allLanguages {
		srcLang := srcLang
		t.Run(srcLang, func(t *testing.T) {
			t.Parallel()
			workDir := t.TempDir()
			var srcFile string
			if srcLang == "go" {
				srcFile = filepath.Join(workDir, "model.go")
				copyFile(t, origModel, srcFile)
			} else {
				genExt := generatedSourceExt(srcLang)
				generatedPath := filepath.Join(fixtureDir, "model_benc."+genExt)
				srcFile = filepath.Join(workDir, "model"+filepath.Ext(generatedPath))
				copyFile(t, generatedPath, srcFile)
			}

			ctx := parseSource(t, srcFile)
			if got := signature(ctx); !reflect.DeepEqual(got, wantSig) {
				t.Fatalf("Go AST mismatch for source %s\ngot:  %#v\nwant: %#v", srcLang, got, wantSig)
			}

			generateAllTargets(t, ctx)
			first := generatedFilesMap(t, workDir)
			generateAllTargets(t, ctx)
			second := generatedFilesMap(t, workDir)
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("generated files changed on repeated generation for source %s", srcLang)
			}
		})
	}
}

// TestGeneratedWire executes the full 12x12 source -> Go AST -> target matrix.
// Each target checks only its own toolchain, runs generated tests where present,
// and compares the nonzero wire bytes against the Go reference implementation.
// Replaces testdata/conformance/generated-native.sh, examples/quickstart.sh,
// and the external-compiler portions of cmd/generator/common/pipeline_test.go.
func TestGeneratedWire(t *testing.T) {
	root := repoRoot(t)
	wantWire := referenceWireHex(t, root)

	fixtureDir := t.TempDir()
	origModel := filepath.Join(fixtureDir, "model.go")
	copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), origModel)
	generateAllTargets(t, parseSource(t, origModel))

	for _, srcLang := range allLanguages {
		srcLang := srcLang
		t.Run(srcLang, func(t *testing.T) {
			for _, dstLang := range allLanguages {
				dstLang := dstLang
				t.Run(dstLang, func(t *testing.T) {
					t.Parallel()
					workDir := t.TempDir()
					var srcFile string
					if srcLang == "go" {
						srcFile = filepath.Join(workDir, "model.go")
						copyFile(t, origModel, srcFile)
					} else {
						genExt := generatedSourceExt(srcLang)
						generatedPath := filepath.Join(fixtureDir, "model_benc."+genExt)
						srcFile = filepath.Join(workDir, "model"+filepath.Ext(generatedPath))
						copyFile(t, generatedPath, srcFile)
					}

					ctx := parseSource(t, srcFile)
					generateTarget(t, ctx, dstLang)
					verifyTarget(t, root, workDir, srcLang, dstLang, ctx.PkgName, wantWire)
				})
			}
		})
	}
}

func verifyTarget(t *testing.T, root, dir, srcLang, dstLang, pkgName, wantWire string) {
	t.Helper()
	valuesDir := filepath.Join(root, "testdata", "conformance", "values")

	switch dstLang {
	case "go":
		goBin := goBinary(t)
		writeFile(t, filepath.Join(dir, "go.mod"), fmt.Sprintf(
			"module generated\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n",
			root,
		))
		goDir := filepath.Join(dir, "gopkg")
		copyFile(t, filepath.Join(dir, "model_benc.go"), filepath.Join(goDir, "model_benc.go"))
		copyFile(t, filepath.Join(dir, "model_benc_test.go"), filepath.Join(goDir, "model_benc_test.go"))
		valGo, err := os.ReadFile(filepath.Join(valuesDir, "value_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		if pkgName != "" && pkgName != "models" {
			valGo = []byte(strings.Replace(string(valGo), "package models", "package "+pkgName, 1))
		}
		writeFile(t, filepath.Join(goDir, "value_test.go"), string(valGo))
		if srcLang == "go" {
			copyFile(t, filepath.Join(dir, "model.go"), filepath.Join(goDir, "model.go"))
		}
		out := runCmd(t, dir, nil, goBin, "test", "-mod=mod", "-v", "./gopkg")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "c":
		requireTools(t, "gcc")
		cStdDir := filepath.Join(root, "std", "c")
		copyFile(t, filepath.Join(valuesDir, "value.c"), filepath.Join(dir, "value.c"))
		runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd.o")
		runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-I"+cStdDir, "model_benc.c", "model_benc_test.c", "bstd.o", "-o", "c-test")
		runCmd(t, dir, nil, filepath.Join(dir, "c-test"))
		runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-I"+cStdDir, "model_benc.c", "value.c", "bstd.o", "-o", "value-c")
		out := runCmd(t, dir, nil, filepath.Join(dir, "value-c"))
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "cpp":
		requireTools(t, "g++")
		cppStdDir := filepath.Join(root, "std", "c++")
		valCpp, err := os.ReadFile(filepath.Join(valuesDir, "value.cpp"))
		if err != nil {
			t.Fatal(err)
		}
		if pkgName != "" && pkgName != "models" {
			valCpp = []byte(strings.Replace(string(valCpp), "using namespace models;", "using namespace "+pkgName+";", 1))
		}
		writeFile(t, filepath.Join(dir, "value.cpp"), string(valCpp))
		runCmd(t, dir, nil, "g++", "-std=c++20", "-Wall", "-Wextra", "-Werror", "-I"+cppStdDir, "model_benc_test.cpp", "-o", "cpp-test")
		runCmd(t, dir, nil, filepath.Join(dir, "cpp-test"))
		runCmd(t, dir, nil, "g++", "-std=c++20", "-Wall", "-Wextra", "-Werror", "-I"+cppStdDir, "value.cpp", "-o", "value-cpp")
		out := runCmd(t, dir, nil, filepath.Join(dir, "value-cpp"))
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "js":
		requireTools(t, "node")
		copyFile(t, filepath.Join(root, "std", "javascript", "std.js"), filepath.Join(dir, "std.js"))
		copyFile(t, filepath.Join(valuesDir, "value.js"), filepath.Join(dir, "value.js"))
		runCmd(t, dir, nil, "node", "model_benc_test.js")
		out := runCmd(t, dir, nil, "node", "value.js")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "ts":
		requireTools(t, "npx")
		copyFile(t, filepath.Join(root, "std", "javascript", "std.d.ts"), filepath.Join(dir, "std.d.ts"))
		writeFile(t, filepath.Join(dir, "consumer.ts"), `import { Root, Child, Labels } from './model_benc';
import { DecodeDepth, Time } from './std';

const child = new Child();
child.ID = 1n;
const labels = new Labels();
labels.set('k', -5);
const root = new Root();
root.When = new Time(1n);
root.NegWhen = new Time(-1n);
const buf = new Uint8Array(root.size());
const written: number = root.marshal(0, buf);
const [uEnd, decoded] = root.unmarshal(0, buf);
const [dEnd, decodedWithDepth] = root.unmarshalWithDepth(0, buf, new DecodeDepth(128));
void child; void labels; void written; void uEnd; void decoded; void dEnd; void decodedWithDepth;
`)
		runCmd(t, dir, nil, "npx", "--yes", "--package", "typescript@5.9.3", "tsc", "--strict", "--noEmit", "--target", "es2020", "--module", "commonjs", "--moduleResolution", "node", "model_benc.d.ts", "consumer.ts")

	case "py":
		requireTools(t, "python3")
		copyFile(t, filepath.Join(root, "std", "python", "bstd.py"), filepath.Join(dir, "bstd.py"))
		copyFile(t, filepath.Join(valuesDir, "value.py"), filepath.Join(dir, "value.py"))
		runCmd(t, dir, nil, "python3", "model_benc_test.py")
		out := runCmd(t, dir, nil, "python3", "value.py")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "java":
		requireTools(t, "java")
		copyFile(t, filepath.Join(valuesDir, "value.java"), filepath.Join(dir, "value.java"))
		javaArgs := []string{"com.sun.tools.javac.Main", "-d", dir}
		for _, file := range []string{"Bstd.java", "BencException.java", "BencBufferTooSmallException.java", "BencOverflowException.java"} {
			javaArgs = append(javaArgs, filepath.Join(root, "std", "java", "src", "main", "java", "main", "com", "benc", file))
		}
		javaArgs = append(javaArgs, "model_benc.java", "model_benc_test.java", "value.java")
		runCmd(t, dir, nil, "java", javaArgs...)
		runCmd(t, dir, nil, "java", "-cp", dir, "BencGeneratedTest")
		out := runCmd(t, dir, nil, "java", "-cp", dir, "BencValue")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "rs":
		requireTools(t, "cargo")
		rustDir := filepath.Join(dir, "rust")
		copyFile(t, filepath.Join(dir, "model_benc.rs"), filepath.Join(rustDir, "src", "model_benc.rs"))
		copyFile(t, filepath.Join(dir, "model_benc_test.rs"), filepath.Join(rustDir, "src", "main.rs"))
		copyFile(t, filepath.Join(valuesDir, "value.rs"), filepath.Join(rustDir, "src", "bin", "value.rs"))
		writeFile(t, filepath.Join(rustDir, "Cargo.toml"), fmt.Sprintf(`[package]
name = "benc-generated-smoke"
version = "0.1.0"
edition = "2024"

[dependencies]
benc = { path = %q }
chrono = "0.4.42"
`, filepath.Join(root, "std", "rust")))
		manifest := filepath.Join(rustDir, "Cargo.toml")
		runCmd(t, rustDir, nil, "cargo", "run", "--manifest-path", manifest, "--bin", "benc-generated-smoke")
		out := runCmd(t, rustDir, nil, "cargo", "run", "--manifest-path", manifest, "--bin", "value")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "kt":
		requireTools(t, "gradle")
		ktDir := filepath.Join(dir, "kotlin")
		ktSrc := filepath.Join(ktDir, "src", "main", "kotlin")
		copyFile(t, filepath.Join(root, "std", "kotlin", "src", "main", "kotlin", "Bstd.kt"), filepath.Join(ktSrc, "Bstd.kt"))
		copyFile(t, filepath.Join(dir, "model_benc.kt"), filepath.Join(ktSrc, "model_benc.kt"))
		copyFile(t, filepath.Join(dir, "model_benc_test.kt"), filepath.Join(ktSrc, "model_benc_test.kt"))
		copyFile(t, filepath.Join(valuesDir, "value.kt"), filepath.Join(ktSrc, "value.kt"))
		writeFile(t, filepath.Join(ktDir, "settings.gradle.kts"), `pluginManagement { repositories { gradlePluginPortal() } }
rootProject.name = "generated-smoke"
`)
		writeFile(t, filepath.Join(ktDir, "build.gradle.kts"), `plugins {
    kotlin("jvm") version "1.9.21"
    application
}
repositories { mavenCentral() }
application { mainClass.set("ValueKt") }
kotlin { jvmToolchain(21) }
tasks.register<JavaExec>("runGeneratedTest") {
    group = "verification"
    classpath = sourceSets["main"].runtimeClasspath
    mainClass.set("Model_benc_testKt")
}
`)
		out := runCmd(t, ktDir, gradleJavaEnv(), "gradle", "-p", ktDir, "runGeneratedTest", "run", "--no-daemon")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "cs":
		requireTools(t, "dotnet")
		csGenTestDir := filepath.Join(dir, "csharp_gentest")
		copyFile(t, filepath.Join(root, "std", "c#", "benc", "benc.cs"), filepath.Join(csGenTestDir, "benc.cs"))
		copyFile(t, filepath.Join(dir, "model_benc.cs"), filepath.Join(csGenTestDir, "model_benc.cs"))
		copyFile(t, filepath.Join(dir, "model_benc_test.cs"), filepath.Join(csGenTestDir, "model_benc_test.cs"))
		genTestCsproj := filepath.Join(csGenTestDir, "gentest.csproj")
		writeFile(t, genTestCsproj, `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net9.0</TargetFramework><RollForward>Major</RollForward><Nullable>enable</Nullable><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>
`)
		runCmd(t, csGenTestDir, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "run", "--project", genTestCsproj)

		csDir := filepath.Join(dir, "csharp")
		copyFile(t, filepath.Join(root, "std", "c#", "benc", "benc.cs"), filepath.Join(csDir, "benc.cs"))
		copyFile(t, filepath.Join(dir, "model_benc.cs"), filepath.Join(csDir, "model_benc.cs"))
		copyFile(t, filepath.Join(valuesDir, "value.cs"), filepath.Join(csDir, "value.cs"))
		csproj := filepath.Join(csDir, "smoke.csproj")
		writeFile(t, csproj, `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net9.0</TargetFramework><RollForward>Major</RollForward><Nullable>enable</Nullable><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>
`)
		out := runCmd(t, csDir, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "run", "--project", csproj)
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "swift":
		requireTools(t, "swift")
		swiftDir := filepath.Join(dir, "swift")
		copyFile(t, filepath.Join(root, "std", "swift", "Sources", "Bstd", "Bstd.swift"), filepath.Join(swiftDir, "Sources", "Bstd", "Bstd.swift"))
		copyFile(t, filepath.Join(dir, "model_benc.swift"), filepath.Join(swiftDir, "Sources", "GeneratedTest", "model_benc.swift"))
		copyFile(t, filepath.Join(dir, "model_benc_test.swift"), filepath.Join(swiftDir, "Sources", "GeneratedTest", "model_benc_test.swift"))
		copyFile(t, filepath.Join(dir, "model_benc.swift"), filepath.Join(swiftDir, "Sources", "Smoke", "model_benc.swift"))
		copyFile(t, filepath.Join(valuesDir, "value.swift"), filepath.Join(swiftDir, "Sources", "Smoke", "value.swift"))
		writeFile(t, filepath.Join(swiftDir, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "GeneratedSmoke", targets: [
  .target(name: "Bstd"),
  .executableTarget(name: "GeneratedTest", dependencies: ["Bstd"]),
  .executableTarget(name: "Smoke", dependencies: ["Bstd"])
])
`)
		runCmd(t, swiftDir, nil, "swift", "run", "--package-path", swiftDir, "GeneratedTest")
		out := runCmd(t, swiftDir, nil, "swift", "run", "--package-path", swiftDir, "Smoke")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	case "scala":
		requireTools(t, "sbt")
		scalaDir, err := os.MkdirTemp("", "benc-scala-*")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			for range 5 {
				if os.RemoveAll(scalaDir) == nil {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
		})
		scalaSrc := filepath.Join(scalaDir, "src", "main", "scala")
		copyFile(t, filepath.Join(root, "std", "scala", "src", "main", "scala", "dev", "benc", "benc.scala"), filepath.Join(scalaSrc, "benc.scala"))
		copyFile(t, filepath.Join(dir, "model_benc.scala"), filepath.Join(scalaSrc, "model_benc.scala"))
		copyFile(t, filepath.Join(dir, "model_benc_test.scala"), filepath.Join(scalaSrc, "model_benc_test.scala"))
		copyFile(t, filepath.Join(valuesDir, "value.scala"), filepath.Join(scalaSrc, "value.scala"))
		writeFile(t, filepath.Join(scalaDir, "build.sbt"), "scalaVersion := \"3.4.2\"\n")
		runCmd(t, scalaDir, nil, "sbt", "--batch", "runMain BencGeneratedTest")
		out := runCmd(t, scalaDir, nil, "sbt", "--batch", "runMain BencValue")
		runCmd(t, scalaDir, nil, "sbt", "--batch", "shutdown")
		assertWireMatch(t, dstLang, extractWireHex(t, out), wantWire)

	default:
		t.Fatalf("unhandled target language %q", dstLang)
	}
}

func assertWireMatch(t *testing.T, lang, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s wire mismatch:\n got: %s\nwant: %s", lang, got, want)
	}
}
