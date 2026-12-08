package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

type crossRunner struct {
	run func(t *testing.T, mode string, wiresTxt string) string
}

func prepareCrossRunner(suiteT, t *testing.T, root, suiteDir, lang string) crossRunner {
	t.Helper()
	crossDir := filepath.Join(root, "testdata", "conformance", "cross")
	dir := filepath.Join(suiteDir, lang)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(dir, "model.go")
	copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), modelPath)
	ctx := parseSource(t, modelPath)
	gen := func() {
		g, err := newGenerator(ctx, lang)
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Generate(); err != nil {
			t.Fatalf("generate %s: %v", lang, err)
		}
		if err := g.Tests(); err != nil {
			t.Fatalf("generate %s tests: %v", lang, err)
		}
	}
	gen()

	switch lang {
	case "go":
		goBin := goBinary(t)
		writeFile(t, filepath.Join(dir, "go.mod"), fmt.Sprintf(
			"module crossmod\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n",
			root,
		))
		goDir := filepath.Join(dir, "gopkg")
		copyFile(t, modelPath, filepath.Join(goDir, "model.go"))
		copyFile(t, filepath.Join(dir, "model_benc.go"), filepath.Join(goDir, "model_benc.go"))
		copyFile(t, filepath.Join(dir, "model_benc_test.go"), filepath.Join(goDir, "model_benc_test.go"))
		copyFile(t, filepath.Join(crossDir, "cross_test.go"), filepath.Join(goDir, "cross_test.go"))
		bin := filepath.Join(dir, "cross-go.test")
		runCmd(t, dir, nil, goBin, "test", "-mod=mod", "-c", "-o", bin, "./gopkg")
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(goDir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, goDir, []string{"BENC_CROSS_MODE=" + mode}, bin, "-test.run=^TestCross$")
		}}

	case "c":
		requireTools(t, "gcc")
		cStdDir := filepath.Join(root, "std", "c")
		copyFile(t, filepath.Join(crossDir, "cross.c"), filepath.Join(dir, "cross.c"))
		runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd.o")
		bin := filepath.Join(dir, "cross-c")
		runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-I"+cStdDir, "model_benc.c", "cross.c", "bstd.o", "-o", bin)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(dir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, dir, []string{"BENC_CROSS_MODE=" + mode}, bin)
		}}

	case "cpp":
		requireTools(t, "g++")
		cppStdDir := filepath.Join(root, "std", "c++")
		copyFile(t, filepath.Join(crossDir, "cross.cpp"), filepath.Join(dir, "cross.cpp"))
		bin := filepath.Join(dir, "cross-cpp")
		runCmd(t, dir, nil, "g++", "-std=c++20", "-Wall", "-Wextra", "-Werror", "-I"+cppStdDir, "cross.cpp", "-o", bin)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(dir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, dir, []string{"BENC_CROSS_MODE=" + mode}, bin)
		}}

	case "js":
		requireTools(t, "node")
		copyFile(t, filepath.Join(root, "std", "javascript", "std.js"), filepath.Join(dir, "std.js"))
		copyFile(t, filepath.Join(crossDir, "cross.js"), filepath.Join(dir, "cross.js"))
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(dir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, dir, []string{"BENC_CROSS_MODE=" + mode}, "node", "cross.js")
		}}

	case "py":
		requireTools(t, "python3")
		copyFile(t, filepath.Join(root, "std", "python", "bstd.py"), filepath.Join(dir, "bstd.py"))
		copyFile(t, filepath.Join(crossDir, "cross.py"), filepath.Join(dir, "cross.py"))
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(dir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, dir, []string{"BENC_CROSS_MODE=" + mode}, "python3", "cross.py")
		}}

	case "java":
		requireTools(t, "java")
		copyFile(t, filepath.Join(crossDir, "cross.java"), filepath.Join(dir, "cross.java"))
		javaArgs := []string{"com.sun.tools.javac.Main", "-d", dir}
		for _, file := range []string{"Bstd.java", "BencException.java", "BencBufferTooSmallException.java", "BencOverflowException.java"} {
			javaArgs = append(javaArgs, filepath.Join(root, "std", "java", "src", "main", "java", "main", "com", "benc", file))
		}
		javaArgs = append(javaArgs, "model_benc.java", "cross.java")
		runCmd(t, dir, nil, "java", javaArgs...)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(dir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, dir, []string{"BENC_CROSS_MODE=" + mode}, "java", "-cp", dir, "BencCross")
		}}

	case "rs":
		requireTools(t, "cargo")
		rustDir := filepath.Join(dir, "rust")
		copyFile(t, filepath.Join(dir, "model_benc.rs"), filepath.Join(rustDir, "src", "model_benc.rs"))
		copyFile(t, filepath.Join(crossDir, "cross.rs"), filepath.Join(rustDir, "src", "bin", "cross.rs"))
		manifest := filepath.Join(rustDir, "Cargo.toml")
		writeFile(t, manifest, fmt.Sprintf(`[package]
name = "benc-cross"
version = "0.1.0"
edition = "2024"

[dependencies]
benc = { path = %q }
chrono = "0.4.42"
`, filepath.Join(root, "std", "rust")))
		runCmd(t, rustDir, nil, "cargo", "build", "--manifest-path", manifest, "--bin", "cross")
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(rustDir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, rustDir, []string{"BENC_CROSS_MODE=" + mode}, "cargo", "run", "--quiet", "--manifest-path", manifest, "--bin", "cross")
		}}

	case "kt":
		requireTools(t, "gradle")
		ktDir := filepath.Join(dir, "kotlin")
		ktSrc := filepath.Join(ktDir, "src", "main", "kotlin")
		copyFile(t, filepath.Join(root, "std", "kotlin", "src", "main", "kotlin", "Bstd.kt"), filepath.Join(ktSrc, "Bstd.kt"))
		copyFile(t, filepath.Join(dir, "model_benc.kt"), filepath.Join(ktSrc, "model_benc.kt"))
		copyFile(t, filepath.Join(crossDir, "cross.kt"), filepath.Join(ktSrc, "cross.kt"))
		writeFile(t, filepath.Join(ktDir, "settings.gradle.kts"), `pluginManagement { repositories { gradlePluginPortal() } }
rootProject.name = "generated-cross"
`)
		writeFile(t, filepath.Join(ktDir, "build.gradle.kts"), `plugins {
    kotlin("jvm") version "1.9.21"
    application
}
repositories { mavenCentral() }
application { mainClass.set("CrossKt") }
kotlin { jvmToolchain(21) }
`)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(ktDir, "wires.txt"), wiresTxt)
			}
			env := append(gradleJavaEnv(), "BENC_CROSS_MODE="+mode)
			return runCmd(t, ktDir, env, "gradle", "-p", ktDir, "run", "--no-daemon")
		}}

	case "cs":
		requireTools(t, "dotnet")
		csDir := filepath.Join(dir, "csharp")
		copyFile(t, filepath.Join(root, "std", "c#", "benc", "benc.cs"), filepath.Join(csDir, "benc.cs"))
		copyFile(t, filepath.Join(dir, "model_benc.cs"), filepath.Join(csDir, "model_benc.cs"))
		copyFile(t, filepath.Join(crossDir, "cross.cs"), filepath.Join(csDir, "cross.cs"))
		csproj := filepath.Join(csDir, "cross.csproj")
		writeFile(t, csproj, `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net9.0</TargetFramework><RollForward>Major</RollForward><Nullable>enable</Nullable><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>
`)
		runCmd(t, csDir, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "build", csproj)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(csDir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, csDir, []string{"DOTNET_ROLL_FORWARD=Major", "BENC_CROSS_MODE=" + mode}, "dotnet", "run", "--no-build", "--project", csproj)
		}}

	case "swift":
		requireTools(t, "swift")
		swiftDir := filepath.Join(dir, "swift")
		copyFile(t, filepath.Join(root, "std", "swift", "Sources", "Bstd", "Bstd.swift"), filepath.Join(swiftDir, "Sources", "Bstd", "Bstd.swift"))
		copyFile(t, filepath.Join(dir, "model_benc.swift"), filepath.Join(swiftDir, "Sources", "Cross", "model_benc.swift"))
		copyFile(t, filepath.Join(crossDir, "cross.swift"), filepath.Join(swiftDir, "Sources", "Cross", "cross.swift"))
		writeFile(t, filepath.Join(swiftDir, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "GeneratedCross", targets: [
  .target(name: "Bstd"),
  .executableTarget(name: "Cross", dependencies: ["Bstd"])
])
`)
		runCmd(t, swiftDir, nil, "swift", "build", "--package-path", swiftDir)
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(swiftDir, "wires.txt"), wiresTxt)
			}
			return runCmd(t, swiftDir, []string{"BENC_CROSS_MODE=" + mode}, "swift", "run", "--skip-build", "--package-path", swiftDir, "Cross")
		}}

	case "scala":
		requireTools(t, "sbt")
		scalaDir, err := os.MkdirTemp("", "benc-scala-cross-*")
		if err != nil {
			t.Fatal(err)
		}
		suiteT.Cleanup(func() {
			_ = os.RemoveAll(scalaDir)
		})
		scalaSrc := filepath.Join(scalaDir, "src", "main", "scala")
		copyFile(t, filepath.Join(root, "std", "scala", "src", "main", "scala", "dev", "benc", "benc.scala"), filepath.Join(scalaSrc, "benc.scala"))
		copyFile(t, filepath.Join(dir, "model_benc.scala"), filepath.Join(scalaSrc, "model_benc.scala"))
		copyFile(t, filepath.Join(crossDir, "cross.scala"), filepath.Join(scalaSrc, "cross.scala"))
		writeFile(t, filepath.Join(scalaDir, "build.sbt"), "scalaVersion := \"3.4.2\"\n")
		return crossRunner{run: func(t *testing.T, mode, wiresTxt string) string {
			if wiresTxt != "" {
				writeFile(t, filepath.Join(scalaDir, "wires.txt"), wiresTxt)
			}
			out := runCmd(t, scalaDir, []string{"BENC_CROSS_MODE=" + mode}, "sbt", "--batch", "runMain BencCross")
			if mode == "decode" {
				runCmd(t, scalaDir, nil, "sbt", "--batch", "shutdown")
			}
			return out
		}}

	default:
		t.Fatalf("unhandled language %q", lang)
		return crossRunner{}
	}
}

func TestCrossDecode(suiteT *testing.T) {
	root := repoRoot(suiteT)
	suiteDir := suiteT.TempDir()
	var mu sync.Mutex
	runners := make(map[string]crossRunner)
	wires := make(map[string]string)

	suiteT.Run("encode", func(t *testing.T) {
		for _, lang := range executableLanguages {
			lang := lang
			t.Run(lang, func(t *testing.T) {
				t.Parallel()
				r := prepareCrossRunner(suiteT, t, root, suiteDir, lang)
				out := r.run(t, "encode", "")
				hexWire := extractWireHex(t, out)
				mu.Lock()
				runners[lang] = r
				wires[lang] = hexWire
				mu.Unlock()
			})
		}
	})

	if len(wires) == 0 {
		suiteT.Fatal("no cross-decode producers succeeded")
	}

	keys := make([]string, 0, len(wires))
	for k := range wires {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var wiresBuf strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&wiresBuf, "%s=%s\n", k, wires[k])
	}
	wiresTxt := wiresBuf.String()

	suiteT.Run("decode", func(t *testing.T) {
		for _, lang := range keys {
			lang := lang
			r := runners[lang]
			t.Run(lang, func(t *testing.T) {
				t.Parallel()
				r.run(t, "decode", wiresTxt)
			})
		}
	})
}
