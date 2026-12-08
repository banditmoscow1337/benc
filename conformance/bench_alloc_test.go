package conformance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

type allocMetric struct {
	op     string
	nsOp   float64
	allocs int64
	bytes  int64
}

var benchLineRe = regexp.MustCompile(`^([a-z]+)\s+([^:]+):\s+([0-9]+(?:\.[0-9]+)?)\s+ns/op,\s+(-?[0-9]+)\s+allocs/op,\s+([0-9]+)\s+B/op$`)

func parseBenchMetrics(t *testing.T, lang, out string) map[string]allocMetric {
	t.Helper()
	metrics := make(map[string]allocMetric)
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		m := benchLineRe.FindStringSubmatch(line)
		if m == nil || m[1] != lang {
			continue
		}
		nsOp, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			t.Fatalf("parse ns/op in %q: %v", line, err)
		}
		allocs, err := strconv.ParseInt(m[4], 10, 64)
		if err != nil {
			t.Fatalf("parse allocs/op in %q: %v", line, err)
		}
		bytes, err := strconv.ParseInt(m[5], 10, 64)
		if err != nil {
			t.Fatalf("parse B/op in %q: %v", line, err)
		}
		op := strings.TrimSpace(m[2])
		metrics[op] = allocMetric{op: op, nsOp: nsOp, allocs: allocs, bytes: bytes}
		t.Logf("%s", line)
	}
	if len(metrics) == 0 {
		t.Fatalf("%s emitted no standardized benchmark lines:\n%s", lang, out)
	}
	return metrics
}

func assertZeroOps(t *testing.T, lang string, metrics map[string]allocMetric, ops ...string) {
	t.Helper()
	for _, op := range ops {
		m, ok := metrics[op]
		if !ok {
			t.Fatalf("%s missing metric %q", lang, op)
		}
		if m.allocs != 0 || m.bytes != 0 {
			t.Fatalf("%s %s allocated %d allocs/op, %d B/op, want 0", lang, op, m.allocs, m.bytes)
		}
	}
}

func assertOpsPresent(t *testing.T, lang string, metrics map[string]allocMetric, ops ...string) {
	t.Helper()
	for _, op := range ops {
		if _, ok := metrics[op]; !ok {
			t.Fatalf("%s missing metric %q", lang, op)
		}
	}
}

func TestAllocBudgets(t *testing.T) {
	root := repoRoot(t)
	benchDir := filepath.Join(root, "testdata", "conformance", "bench")
	modelSrc := filepath.Join(benchDir, "bench_model.go")

	for _, lang := range executableLanguages {
		lang := lang
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			modelPath := filepath.Join(dir, "bench_model.go")
			copyFile(t, modelSrc, modelPath)
			generateTarget(t, parseSource(t, modelPath), lang)

			switch lang {
			case "go":
				goBin := goBinary(t)
				writeFile(t, filepath.Join(dir, "go.mod"), fmt.Sprintf(
					"module benchmod\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n",
					root,
				))
				goDir := filepath.Join(dir, "gopkg")
				copyFile(t, modelPath, filepath.Join(goDir, "bench_model.go"))
				copyFile(t, filepath.Join(dir, "bench_model_benc.go"), filepath.Join(goDir, "bench_model_benc.go"))
				copyFile(t, filepath.Join(dir, "bench_model_benc_test.go"), filepath.Join(goDir, "bench_model_benc_test.go"))
				copyFile(t, filepath.Join(benchDir, "bench_test.go"), filepath.Join(goDir, "bench_test.go"))
				out := runCmd(t, dir, nil, goBin, "test", "-mod=mod", "-v", "-bench=.", "-benchmem", "-benchtime=20ms", "./gopkg")
				m := parseBenchMetrics(t, "go", out)
				assertZeroOps(t, "go", m,
					"Flat.Size", "Flat.Marshal", "Flat.AppendMarshal", "Flat.Unmarshal", "Flat.UnmarshalWithDepth",
					"Root.Size", "Root.Marshal", "Root.AppendMarshal", "RootNoMapSlices.UnmarshalZeroCopyReuse",
				)
				assertOpsPresent(t, "go", m, "Root.Unmarshal", "Root.UnmarshalWithDepth", "Root.UnmarshalZeroCopy", "Root.UnmarshalReuse", "Root.UnmarshalZeroCopyReuse")
				if m["Root.Unmarshal"].allocs > m["Root.UnmarshalWithDepth"].allocs {
					t.Fatalf("go Root.Unmarshal %d > Root.UnmarshalWithDepth %d", m["Root.Unmarshal"].allocs, m["Root.UnmarshalWithDepth"].allocs)
				}
				if m["Root.UnmarshalZeroCopy"].allocs > 13 {
					t.Fatalf("go Root.UnmarshalZeroCopy allocs=%d > 13", m["Root.UnmarshalZeroCopy"].allocs)
				}
				if m["Root.UnmarshalReuse"].allocs > 11 {
					t.Fatalf("go Root.UnmarshalReuse allocs=%d > 11", m["Root.UnmarshalReuse"].allocs)
				}
				if m["Root.UnmarshalZeroCopyReuse"].allocs > 1 || m["Root.UnmarshalZeroCopyReuse"].bytes > 16 {
					t.Fatalf("go Root.UnmarshalZeroCopyReuse allocs=%d bytes=%d exceeded (1, 16)", m["Root.UnmarshalZeroCopyReuse"].allocs, m["Root.UnmarshalZeroCopyReuse"].bytes)
				}

			case "c":
				requireTools(t, "gcc")
				cStdDir := filepath.Join(root, "std", "c")
				copyFile(t, filepath.Join(cStdDir, "benc.h"), filepath.Join(dir, "benc.h"))
				copyFile(t, filepath.Join(benchDir, "bench.c"), filepath.Join(dir, "bench.c"))
				runCmd(t, dir, nil, "gcc", "-std=c17", "-O2", "-Wall", "-Wextra", "-Werror", "-I"+dir, "bench.c", "-o", "bench-c")
				out := runCmd(t, dir, nil, filepath.Join(dir, "bench-c"))
				m := parseBenchMetrics(t, "c", out)
				assertZeroOps(t, "c", m, "Flat.Size", "Flat.Marshal", "Flat.Unmarshal", "Root.Size", "Root.Marshal")
				assertOpsPresent(t, "c", m, "Root.Unmarshal")

			case "cpp":
				requireTools(t, "g++")
				cppStdDir := filepath.Join(root, "std", "c++")
				copyFile(t, filepath.Join(benchDir, "bench.cpp"), filepath.Join(dir, "bench.cpp"))
				runCmd(t, dir, nil, "g++", "-std=c++20", "-O2", "-Wall", "-Wextra", "-Werror", "-I"+cppStdDir, "-I"+dir, "bench.cpp", "-o", "bench-cpp")
				out := runCmd(t, dir, nil, filepath.Join(dir, "bench-cpp"))
				m := parseBenchMetrics(t, "cpp", out)
				assertZeroOps(t, "cpp", m, "Flat.Size", "Flat.Marshal", "Flat.Unmarshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal")
				assertOpsPresent(t, "cpp", m, "Root.UnmarshalWithDepth")

			case "rs":
				requireTools(t, "cargo")
				rustDir := filepath.Join(dir, "rust")
				copyFile(t, filepath.Join(dir, "bench_model_benc.rs"), filepath.Join(rustDir, "src", "bench_model_benc.rs"))
				copyFile(t, filepath.Join(benchDir, "bench.rs"), filepath.Join(rustDir, "src", "bin", "bench.rs"))
				manifest := filepath.Join(rustDir, "Cargo.toml")
				writeFile(t, manifest, fmt.Sprintf(`[package]
name = "benc-bench"
version = "0.1.0"
edition = "2024"

[dependencies]
benc = { path = %q }
chrono = "0.4.42"
`, filepath.Join(root, "std", "rust")))
				out := runCmd(t, rustDir, nil, "cargo", "run", "--release", "--quiet", "--manifest-path", manifest, "--bin", "bench")
				m := parseBenchMetrics(t, "rs", out)
				assertZeroOps(t, "rs", m, "Flat.Size", "Flat.Marshal", "Flat.Unmarshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal")
				assertOpsPresent(t, "rs", m, "Root.UnmarshalWithDepth")

			case "cs":
				requireTools(t, "dotnet")
				csDir := filepath.Join(dir, "csharp")
				copyFile(t, filepath.Join(root, "std", "c#", "benc", "benc.cs"), filepath.Join(csDir, "benc.cs"))
				copyFile(t, filepath.Join(dir, "bench_model_benc.cs"), filepath.Join(csDir, "bench_model_benc.cs"))
				copyFile(t, filepath.Join(benchDir, "bench.cs"), filepath.Join(csDir, "bench.cs"))
				csproj := filepath.Join(csDir, "bench.csproj")
				writeFile(t, csproj, `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net9.0</TargetFramework><RollForward>Major</RollForward><Nullable>enable</Nullable><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>
`)
				out := runCmd(t, csDir, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "run", "-c", "Release", "--project", csproj)
				m := parseBenchMetrics(t, "cs", out)
				assertZeroOps(t, "cs", m, "Flat.Size", "Flat.Marshal")
				for _, op := range []string{"Flat.Unmarshal", "Flat.UnmarshalWithDepth"} {
					got, ok := m[op]
					if !ok {
						t.Fatalf("cs missing metric %q", op)
					}
					if got.bytes > 640 {
						t.Fatalf("cs %s bytes/op=%d exceeds budget 640", op, got.bytes)
					}
				}
				assertOpsPresent(t, "cs", m, "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "java":
				requireTools(t, "java")
				copyFile(t, filepath.Join(benchDir, "bench.java"), filepath.Join(dir, "bench.java"))
				javaArgs := []string{"com.sun.tools.javac.Main", "-d", dir}
				for _, file := range []string{"Bstd.java", "BencException.java", "BencBufferTooSmallException.java", "BencOverflowException.java"} {
					javaArgs = append(javaArgs, filepath.Join(root, "std", "java", "src", "main", "java", "main", "com", "benc", file))
				}
				javaArgs = append(javaArgs, "bench_model_benc.java", "bench.java")
				runCmd(t, dir, nil, "java", javaArgs...)
				out := runCmd(t, dir, nil, "java", "-cp", dir, "BencBench")
				m := parseBenchMetrics(t, "java", out)
				assertOpsPresent(t, "java", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "kt":
				requireTools(t, "gradle")
				ktDir := filepath.Join(dir, "kotlin")
				ktSrc := filepath.Join(ktDir, "src", "main", "kotlin")
				copyFile(t, filepath.Join(root, "std", "kotlin", "src", "main", "kotlin", "Bstd.kt"), filepath.Join(ktSrc, "Bstd.kt"))
				copyFile(t, filepath.Join(dir, "bench_model_benc.kt"), filepath.Join(ktSrc, "bench_model_benc.kt"))
				copyFile(t, filepath.Join(benchDir, "bench.kt"), filepath.Join(ktSrc, "bench.kt"))
				writeFile(t, filepath.Join(ktDir, "settings.gradle.kts"), `pluginManagement { repositories { gradlePluginPortal() } }
rootProject.name = "generated-bench"
`)
				writeFile(t, filepath.Join(ktDir, "build.gradle.kts"), `plugins {
    kotlin("jvm") version "1.9.21"
    application
}
repositories { mavenCentral() }
application { mainClass.set("BenchKt") }
kotlin { jvmToolchain(21) }
`)
				out := runCmd(t, ktDir, gradleJavaEnv(), "gradle", "-p", ktDir, "run", "--no-daemon")
				m := parseBenchMetrics(t, "kt", out)
				assertOpsPresent(t, "kt", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "scala":
				requireTools(t, "sbt")
				scalaDir, err := os.MkdirTemp("", "benc-scala-bench-*")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(scalaDir) })
				scalaSrc := filepath.Join(scalaDir, "src", "main", "scala")
				copyFile(t, filepath.Join(root, "std", "scala", "src", "main", "scala", "dev", "benc", "benc.scala"), filepath.Join(scalaSrc, "benc.scala"))
				copyFile(t, filepath.Join(dir, "bench_model_benc.scala"), filepath.Join(scalaSrc, "bench_model_benc.scala"))
				copyFile(t, filepath.Join(benchDir, "bench.scala"), filepath.Join(scalaSrc, "bench.scala"))
				writeFile(t, filepath.Join(scalaDir, "build.sbt"), "scalaVersion := \"3.4.2\"\n")
				out := runCmd(t, scalaDir, nil, "sbt", "--batch", "runMain BencBench")
				runCmd(t, scalaDir, nil, "sbt", "--batch", "shutdown")
				m := parseBenchMetrics(t, "scala", out)
				assertOpsPresent(t, "scala", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "py":
				requireTools(t, "python3")
				copyFile(t, filepath.Join(root, "std", "python", "bstd.py"), filepath.Join(dir, "bstd.py"))
				copyFile(t, filepath.Join(benchDir, "bench.py"), filepath.Join(dir, "bench.py"))
				out := runCmd(t, dir, nil, "python3", "bench.py")
				m := parseBenchMetrics(t, "py", out)
				assertOpsPresent(t, "py", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "js":
				requireTools(t, "node")
				copyFile(t, filepath.Join(root, "std", "javascript", "std.js"), filepath.Join(dir, "std.js"))
				copyFile(t, filepath.Join(benchDir, "bench.js"), filepath.Join(dir, "bench.js"))
				out := runCmd(t, dir, nil, "node", "--expose-gc", "bench.js")
				m := parseBenchMetrics(t, "js", out)
				assertOpsPresent(t, "js", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")

			case "swift":
				requireTools(t, "swift")
				swiftDir := filepath.Join(dir, "swift")
				copyFile(t, filepath.Join(root, "std", "swift", "Sources", "Bstd", "Bstd.swift"), filepath.Join(swiftDir, "Sources", "Bstd", "Bstd.swift"))
				copyFile(t, filepath.Join(dir, "bench_model_benc.swift"), filepath.Join(swiftDir, "Sources", "Bench", "bench_model_benc.swift"))
				copyFile(t, filepath.Join(benchDir, "bench.swift"), filepath.Join(swiftDir, "Sources", "Bench", "bench.swift"))
				writeFile(t, filepath.Join(swiftDir, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "GeneratedBench", targets: [
  .target(name: "Bstd"),
  .executableTarget(name: "Bench", dependencies: ["Bstd"])
])
`)
				out := runCmd(t, swiftDir, nil, "swift", "run", "-c", "release", "--package-path", swiftDir, "Bench")
				m := parseBenchMetrics(t, "swift", out)
				assertOpsPresent(t, "swift", m, "Flat.Size", "Flat.Marshal", "Flat.UnmarshalWithDepth", "Root.Size", "Root.Marshal", "Root.UnmarshalWithDepth")
			}
		})
	}
}
