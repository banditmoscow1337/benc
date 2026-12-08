package conformance_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

var (
	hardeningOnce sync.Once
	hardeningHex  map[string]string
	hardeningErr  error
)

func hardeningFixtures(t *testing.T, root string) map[string]string {
	t.Helper()
	goBin := goBinary(t)
	hardeningOnce.Do(func() {
		dir, err := os.MkdirTemp("", "benc-hardening-fixtures-*")
		if err != nil {
			hardeningErr = err
			return
		}
		defer os.RemoveAll(dir)

		modelBytes, err := os.ReadFile(filepath.Join(root, "testdata", "conformance", "sources", "model.go"))
		if err != nil {
			hardeningErr = err
			return
		}
		modelPath := filepath.Join(dir, "model.go")
		if err := os.WriteFile(modelPath, modelBytes, 0o644); err != nil {
			hardeningErr = err
			return
		}
		ctx := parseSource(t, modelPath)
		generateTarget(t, ctx, "go")

		goDir := filepath.Join(dir, "gopkg")
		if err := os.MkdirAll(goDir, 0o755); err != nil {
			hardeningErr = err
			return
		}
		for _, pair := range [][2]string{
			{modelPath, filepath.Join(goDir, "model.go")},
			{filepath.Join(dir, "model_benc.go"), filepath.Join(goDir, "model_benc.go")},
		} {
			data, err := os.ReadFile(pair[0])
			if err != nil {
				hardeningErr = err
				return
			}
			if err := os.WriteFile(pair[1], data, 0o644); err != nil {
				hardeningErr = err
				return
			}
		}

		fixtureSrc := `package models

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math"
	"testing"
	"time"

	bstd "github.com/banditmoscow1337/benc/v2/std/golang"
)

func TestEmitHardeningFixtures(t *testing.T) {
	optNums := [2]int32{-10, 20}
	v := Root{
		S:             "A\x00B",
		EmptyS:        "",
		Flag:          true,
		I:             -7,
		U:             300,
		PtrVal:        9001,
		I8:            -42,
		I16:           -1234,
		I32:           -123456,
		I64Min:        math.MinInt64,
		I64Max:        math.MaxInt64,
		Count:         201,
		U16:           65000,
		U32:           4000000000,
		U64Max:        math.MaxUint64,
		F32:           -12.5,
		F64:           12345.625,
		R:             1071,
		Fixed:         [3]byte{1, 2, 3},
		Numbers:       [2]int32{-2, 5},
		FixedChildren: [2]Child{{ID: 11, Text: "fc1", Scores: []uint8{1, 2}}, {ID: 12, Text: "fc2", Scores: []uint8{}}},
		Raw:           []byte{0, 255},
		EmptyRaw:      []byte{},
		Children:      []Child{{ID: -9, Text: "x", Scores: []uint8{4, 5}}},
		EmptyChildren: []Child{},
		Groups:        [][]byte{{0, 1}},
		Matrix:        [][]int32{{1, -2}, {}, {3}},
		P:             &Child{ID: 3, Text: "p", Scores: []uint8{6}},
		NilP:          nil,
		OptNums:       &optNums,
		Dict:          map[string]Child{"d": {ID: 4, Text: "z", Scores: []uint8{7}}},
		EmptyDict:     map[string]Child{},
		MapSlices:     map[string][]int32{"ms": {-3, 7}},
		PtrMap:        map[uint64]*Child{math.MaxUint64: {ID: 8, Text: "pm", Scores: []uint8{9}}},
		Named:         Labels{"n": -5},
		When:          time.Unix(123456789, 123),
		NegWhen:       time.Unix(-1, 999999999),
	}

	valid := make([]byte, v.Size())
	if n := v.Marshal(0, valid); n != len(valid) {
		t.Fatalf("marshal valid: %d != %d", n, len(valid))
	}

	badUTF8 := append([]byte(nil), valid...)
	if badUTF8[0] != 3 || badUTF8[1] != 'A' || badUTF8[2] != 0 || badUTF8[3] != 'B' {
		t.Fatalf("unexpected Root.S prefix: %x", badUTF8[:4])
	}
	badUTF8[1], badUTF8[2], badUTF8[3] = 0xFF, 0xFE, 0xFF

	preFixed := bstd.SizeString(v.S) + bstd.SizeString(v.EmptyS) + bstd.SizeBool(v.Flag) +
		bstd.SizeInt(v.I) + bstd.SizeUint(v.U) + bstd.SizeUint(uint(v.PtrVal)) +
		bstd.SizeInt8(v.I8) + bstd.SizeInt16(v.I16) + bstd.SizeInt32(v.I32) + bstd.SizeInt64(v.I64Min) + bstd.SizeInt64(v.I64Max) +
		bstd.SizeByte() + bstd.SizeUint16(v.U16) + bstd.SizeUint32(v.U32) + bstd.SizeUint64(v.U64Max) +
		bstd.SizeFloat32(v.F32) + bstd.SizeFloat64(v.F64) + bstd.SizeInt32(v.R)
	if !bytes.Equal(valid[preFixed:preFixed+3], []byte{1, 2, 3}) {
		t.Fatalf("unexpected Fixed bytes at %d: %x", preFixed, valid[preFixed:preFixed+3])
	}
	truncFixed := valid[:preFixed+1]

	preNumbers := preFixed + bstd.SizeByteArray(3)
	truncNumbers := valid[:preNumbers+4]

	preChildren := preNumbers +
		bstd.SizeArray(v.Numbers[:], func(n int32) int { return bstd.SizeInt32(n) }) +
		bstd.SizeArray(v.FixedChildren[:], func(c Child) int { return c.Size() }) +
		bstd.SizeBytes(v.Raw) + bstd.SizeBytes(v.EmptyRaw)
	childrenSize := bstd.SizeSlice(v.Children, func(c Child) int { return c.Size() })
	termStart := preChildren + childrenSize - 4
	if !bytes.Equal(valid[termStart:termStart+4], []byte{1, 1, 1, 1}) {
		t.Fatalf("unexpected Children terminator at %d: %x", termStart, valid[termStart:termStart+4])
	}
	badTerm := append([]byte(nil), valid...)
	badTerm[termStart+3] = 0x00

	truncEnd := valid[:len(valid)-1]

	preDict := preChildren + childrenSize +
		bstd.SizeSlice(v.EmptyChildren, func(c Child) int { return c.Size() }) +
		bstd.SizeSlice(v.Groups, func(g []byte) int { return bstd.SizeBytes(g) }) +
		bstd.SizeSlice(v.Matrix, func(row []int32) int { return bstd.SizeSlice(row, func(n int32) int { return bstd.SizeInt32(n) }) }) +
		bstd.SizePointer(v.P, func(c Child) int { return c.Size() }) +
		bstd.SizePointer(v.NilP, func(c Child) int { return c.Size() }) +
		bstd.SizePointer(v.OptNums, func(a [2]int32) int { return bstd.SizeArray(a[:], func(n int32) int { return bstd.SizeInt32(n) }) })
	dictSize := bstd.SizeMapFn(v.Dict, bstd.SizeString, func(c Child) int { return c.Size() })
	if valid[preDict] != 1 || valid[preDict+2] != 'd' || valid[preDict+12] != 'z' {
		t.Fatalf("unexpected Dict layout at %d: %x", preDict, valid[preDict:preDict+16])
	}
	if !bytes.Equal(valid[preDict+dictSize-4:preDict+dictSize], []byte{1, 1, 1, 1}) {
		t.Fatalf("unexpected Dict terminator: %x", valid[preDict+dictSize-4:preDict+dictSize])
	}
	midErr := append([]byte(nil), valid...)
	midErr[preDict+12] = 0xFF

	entry := valid[preDict+1 : preDict+dictSize-4]
	dupDict := make([]byte, 0, 1+2*len(entry)+4)
	dupDict = append(dupDict, 2)
	dupDict = append(dupDict, entry...)
	dupDict = append(dupDict, entry...)
	dupDict = append(dupDict, 1, 1, 1, 1)
	dupKey := make([]byte, 0, len(valid)-dictSize+len(dupDict))
	dupKey = append(dupKey, valid[:preDict]...)
	dupKey = append(dupKey, dupDict...)
	dupKey = append(dupKey, valid[preDict+dictSize:]...)

	for _, item := range []struct {
		name string
		data []byte
	}{
		{"valid", valid},
		{"bad_utf8", badUTF8},
		{"bad_term", badTerm},
		{"trunc_end", truncEnd},
		{"trunc_fixed", truncFixed},
		{"trunc_numbers", truncNumbers},
		{"dup_key", dupKey},
		{"mid_err", midErr},
	} {
		fmt.Printf("FIXTURE_%s=%s\n", item.name, hex.EncodeToString(item.data))
	}
}
`
		if err := os.WriteFile(filepath.Join(goDir, "fixtures_gen_test.go"), []byte(fixtureSrc), 0o644); err != nil {
			hardeningErr = err
			return
		}
		goMod := fmt.Sprintf("module generated\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n", root)
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
			hardeningErr = err
			return
		}
		cmd := exec.Command(goBin, "test", "-mod=mod", "-run", "TestEmitHardeningFixtures", "-v", "./gopkg")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		out, err := cmd.CombinedOutput()
		if err != nil {
			hardeningErr = fmt.Errorf("emit hardening fixtures: %v\n%s", err, out)
			return
		}
		parsed := make(map[string]string)
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.HasPrefix(line, "FIXTURE_") {
				continue
			}
			rest := strings.TrimPrefix(line, "FIXTURE_")
			k, val, ok := strings.Cut(rest, "=")
			if ok {
				parsed[strings.TrimSpace(k)] = strings.TrimSpace(val)
			}
		}
		for _, req := range []string{"valid", "bad_utf8", "bad_term", "trunc_end", "trunc_fixed", "trunc_numbers", "dup_key", "mid_err"} {
			if _, ok := parsed[req]; !ok {
				hardeningErr = fmt.Errorf("missing hardening fixture %q in output:\n%s", req, out)
				return
			}
		}
		hardeningHex = parsed
	})
	if hardeningErr != nil {
		t.Fatal(hardeningErr)
	}
	return hardeningHex
}

func writeHardeningWires(t *testing.T, path string, fixtures map[string]string) {
	t.Helper()
	keys := make([]string, 0, len(fixtures))
	for k := range fixtures {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%s\n", k, fixtures[k])
	}
	writeFile(t, path, b.String())
}

var executableLanguages = []string{
	"go", "c", "cpp", "js", "py", "rs", "java", "kt", "cs", "swift", "scala",
}

func TestGeneratedHardening(t *testing.T) {
	root := repoRoot(t)
	fixtures := hardeningFixtures(t, root)
	hardeningDir := filepath.Join(root, "testdata", "conformance", "hardening")

	for _, lang := range executableLanguages {
		lang := lang
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			modelPath := filepath.Join(dir, "model.go")
			copyFile(t, filepath.Join(root, "testdata", "conformance", "sources", "model.go"), modelPath)
			ctx := parseSource(t, modelPath)
			generateTarget(t, ctx, lang)

			switch lang {
			case "go":
				goBin := goBinary(t)
				writeFile(t, filepath.Join(dir, "go.mod"), fmt.Sprintf(
					"module hardening\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n",
					root,
				))
				goDir := filepath.Join(dir, "gopkg")
				copyFile(t, modelPath, filepath.Join(goDir, "model.go"))
				copyFile(t, filepath.Join(dir, "model_benc.go"), filepath.Join(goDir, "model_benc.go"))
				copyFile(t, filepath.Join(dir, "model_benc_test.go"), filepath.Join(goDir, "model_benc_test.go"))
				copyFile(t, filepath.Join(hardeningDir, "hardening_test.go"), filepath.Join(goDir, "hardening_test.go"))
				writeHardeningWires(t, filepath.Join(goDir, "wires.txt"), fixtures)
				runCmd(t, dir, nil, goBin, "test", "-mod=mod", "-v", "./gopkg")

			case "c":
				requireTools(t, "gcc")
				cStdDir := filepath.Join(root, "std", "c")
				copyFile(t, filepath.Join(hardeningDir, "hardening.c"), filepath.Join(dir, "hardening.c"))
				writeHardeningWires(t, filepath.Join(dir, "wires.txt"), fixtures)
				runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd.o")
				runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-I"+cStdDir, "model_benc.c", "hardening.c", "bstd.o", "-o", "hardening-c")
				runCmd(t, dir, nil, filepath.Join(dir, "hardening-c"))

				runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-DBSTD_MAX_DECODE_DEPTH=1", "-DBSTD_IMPLEMENTATION", "-x", "c", "-c", filepath.Join(cStdDir, "benc.h"), "-o", "bstd_d1.o")
				runCmd(t, dir, nil, "gcc", "-std=c17", "-Wall", "-Wextra", "-Werror", "-DBSTD_MAX_DECODE_DEPTH=1", "-DTEST_DEPTH_ONE", "-I"+cStdDir, "model_benc.c", "hardening.c", "bstd_d1.o", "-o", "hardening-c-d1")
				runCmd(t, dir, nil, filepath.Join(dir, "hardening-c-d1"))

			case "cpp":
				requireTools(t, "g++")
				cppStdDir := filepath.Join(root, "std", "c++")
				copyFile(t, filepath.Join(hardeningDir, "hardening.cpp"), filepath.Join(dir, "hardening.cpp"))
				writeHardeningWires(t, filepath.Join(dir, "wires.txt"), fixtures)
				runCmd(t, dir, nil, "g++", "-std=c++20", "-Wall", "-Wextra", "-Werror", "-I"+cppStdDir, "hardening.cpp", "-o", "hardening-cpp")
				runCmd(t, dir, nil, filepath.Join(dir, "hardening-cpp"))

			case "js":
				requireTools(t, "node")
				copyFile(t, filepath.Join(root, "std", "javascript", "std.js"), filepath.Join(dir, "std.js"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.js"), filepath.Join(dir, "hardening.js"))
				writeHardeningWires(t, filepath.Join(dir, "wires.txt"), fixtures)
				runCmd(t, dir, nil, "node", "hardening.js")

			case "py":
				requireTools(t, "python3")
				copyFile(t, filepath.Join(root, "std", "python", "bstd.py"), filepath.Join(dir, "bstd.py"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.py"), filepath.Join(dir, "hardening.py"))
				writeHardeningWires(t, filepath.Join(dir, "wires.txt"), fixtures)
				runCmd(t, dir, nil, "python3", "hardening.py")

			case "rs":
				requireTools(t, "cargo")
				rustDir := filepath.Join(dir, "rust")
				copyFile(t, filepath.Join(dir, "model_benc.rs"), filepath.Join(rustDir, "src", "model_benc.rs"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.rs"), filepath.Join(rustDir, "src", "bin", "hardening.rs"))
				writeHardeningWires(t, filepath.Join(rustDir, "wires.txt"), fixtures)
				writeFile(t, filepath.Join(rustDir, "Cargo.toml"), fmt.Sprintf(`[package]
name = "benc-hardening"
version = "0.1.0"
edition = "2024"

[dependencies]
benc = { path = %q }
chrono = "0.4.42"
`, filepath.Join(root, "std", "rust")))
				runCmd(t, rustDir, nil, "cargo", "run", "--manifest-path", filepath.Join(rustDir, "Cargo.toml"), "--bin", "hardening")

			case "java":
				requireTools(t, "java")
				copyFile(t, filepath.Join(hardeningDir, "hardening.java"), filepath.Join(dir, "hardening.java"))
				writeHardeningWires(t, filepath.Join(dir, "wires.txt"), fixtures)
				javaArgs := []string{"com.sun.tools.javac.Main", "-d", dir}
				for _, file := range []string{"Bstd.java", "BencException.java", "BencBufferTooSmallException.java", "BencOverflowException.java"} {
					javaArgs = append(javaArgs, filepath.Join(root, "std", "java", "src", "main", "java", "main", "com", "benc", file))
				}
				javaArgs = append(javaArgs, "model_benc.java", "hardening.java")
				runCmd(t, dir, nil, "java", javaArgs...)
				runCmd(t, dir, nil, "java", "-cp", dir, "BencHardening")

			case "kt":
				requireTools(t, "gradle")
				ktDir := filepath.Join(dir, "kotlin")
				ktSrc := filepath.Join(ktDir, "src", "main", "kotlin")
				copyFile(t, filepath.Join(root, "std", "kotlin", "src", "main", "kotlin", "Bstd.kt"), filepath.Join(ktSrc, "Bstd.kt"))
				copyFile(t, filepath.Join(dir, "model_benc.kt"), filepath.Join(ktSrc, "model_benc.kt"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.kt"), filepath.Join(ktSrc, "hardening.kt"))
				writeHardeningWires(t, filepath.Join(ktDir, "wires.txt"), fixtures)
				writeFile(t, filepath.Join(ktDir, "settings.gradle.kts"), `pluginManagement { repositories { gradlePluginPortal() } }
rootProject.name = "generated-hardening"
`)
				writeFile(t, filepath.Join(ktDir, "build.gradle.kts"), `plugins {
    kotlin("jvm") version "1.9.21"
    application
}
repositories { mavenCentral() }
application { mainClass.set("HardeningKt") }
kotlin { jvmToolchain(21) }
`)
				runCmd(t, ktDir, gradleJavaEnv(), "gradle", "-p", ktDir, "run", "--no-daemon")

			case "cs":
				requireTools(t, "dotnet")
				csDir := filepath.Join(dir, "csharp")
				copyFile(t, filepath.Join(root, "std", "c#", "benc", "benc.cs"), filepath.Join(csDir, "benc.cs"))
				copyFile(t, filepath.Join(dir, "model_benc.cs"), filepath.Join(csDir, "model_benc.cs"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.cs"), filepath.Join(csDir, "hardening.cs"))
				writeHardeningWires(t, filepath.Join(csDir, "wires.txt"), fixtures)
				csproj := filepath.Join(csDir, "hardening.csproj")
				writeFile(t, csproj, `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net9.0</TargetFramework><RollForward>Major</RollForward><Nullable>enable</Nullable><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>
`)
				runCmd(t, csDir, []string{"DOTNET_ROLL_FORWARD=Major"}, "dotnet", "run", "--project", csproj)

			case "swift":
				requireTools(t, "swift")
				swiftDir := filepath.Join(dir, "swift")
				copyFile(t, filepath.Join(root, "std", "swift", "Sources", "Bstd", "Bstd.swift"), filepath.Join(swiftDir, "Sources", "Bstd", "Bstd.swift"))
				copyFile(t, filepath.Join(dir, "model_benc.swift"), filepath.Join(swiftDir, "Sources", "Hardening", "model_benc.swift"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.swift"), filepath.Join(swiftDir, "Sources", "Hardening", "hardening.swift"))
				writeHardeningWires(t, filepath.Join(swiftDir, "wires.txt"), fixtures)
				writeFile(t, filepath.Join(swiftDir, "Package.swift"), `// swift-tools-version: 6.0
import PackageDescription
let package = Package(name: "GeneratedHardening", targets: [
  .target(name: "Bstd"),
  .executableTarget(name: "Hardening", dependencies: ["Bstd"])
])
`)
				runCmd(t, swiftDir, nil, "swift", "run", "--package-path", swiftDir, "Hardening")

			case "scala":
				requireTools(t, "sbt")
				scalaDir, err := os.MkdirTemp("", "benc-scala-hardening-*")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					_ = os.RemoveAll(scalaDir)
				})
				scalaSrc := filepath.Join(scalaDir, "src", "main", "scala")
				copyFile(t, filepath.Join(root, "std", "scala", "src", "main", "scala", "dev", "benc", "benc.scala"), filepath.Join(scalaSrc, "benc.scala"))
				copyFile(t, filepath.Join(dir, "model_benc.scala"), filepath.Join(scalaSrc, "model_benc.scala"))
				copyFile(t, filepath.Join(hardeningDir, "hardening.scala"), filepath.Join(scalaSrc, "hardening.scala"))
				writeHardeningWires(t, filepath.Join(scalaDir, "wires.txt"), fixtures)
				writeFile(t, filepath.Join(scalaDir, "build.sbt"), "scalaVersion := \"3.4.2\"\n")
				runCmd(t, scalaDir, nil, "sbt", "--batch", "runMain BencHardening")
				runCmd(t, scalaDir, nil, "sbt", "--batch", "shutdown")
			}
		})
	}
}
