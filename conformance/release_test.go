package conformance_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestReleaseMetadata verifies that all published runtime manifests, LICENSE
// copies, and release compatibility notes match cmd/main.go.
func TestReleaseMetadata(t *testing.T) {
	root := repoRoot(t)
	readText := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	version := mustMatch(t, "cmd/main.go", readText("cmd/main.go"), regexp.MustCompile(`const version = "([^"]+)"`))

	versions := map[string]string{
		"generator": version,
		"npm JS/TS": mustJSONVersion(t, "std/javascript/package.json", readText("std/javascript/package.json")),
		"Python":    mustTOMLSectionKey(t, "std/python/pyproject.toml", readText("std/python/pyproject.toml"), "project", "version"),
		"Rust":      mustTOMLSectionKey(t, "std/rust/Cargo.toml", readText("std/rust/Cargo.toml"), "package", "version"),
		"Rust lock": mustCargoLockVersion(t, "std/rust/Cargo.lock", readText("std/rust/Cargo.lock"), "benc"),
		"Java":      mustPomVersion(t, "std/java/pom.xml", readText("std/java/pom.xml")),
		"Kotlin":    mustMatch(t, "std/kotlin/build.gradle.kts", readText("std/kotlin/build.gradle.kts"), regexp.MustCompile(`(?m)^version = "([^"]+)"`)),
		"Scala":     mustMatch(t, "std/scala/build.sbt", readText("std/scala/build.sbt"), regexp.MustCompile(`(?m)^version := "([^"]+)"`)),
		"C#":        mustCsprojVersion(t, "std/c#/benc/benc.csproj", readText("std/c#/benc/benc.csproj")),
		"C":         mustMatch(t, "std/c/CMakeLists.txt", readText("std/c/CMakeLists.txt"), regexp.MustCompile(`project\(benc_c VERSION ([0-9.]+)`)),
		"C++":       mustMatch(t, "std/c++/CMakeLists.txt", readText("std/c++/CMakeLists.txt"), regexp.MustCompile(`project\(benc VERSION ([0-9.]+)`)),
	}
	for name, actual := range versions {
		if actual != version {
			t.Errorf("%s: version %q, expected %q", name, actual, version)
		}
	}

	rootLicense := readText("LICENSE")
	for _, rel := range []string{
		"std/javascript/LICENSE",
		"std/python/LICENSE",
		"std/rust/LICENSE",
		"std/swift/LICENSE",
		"std/java/src/main/resources/META-INF/LICENSE",
		"std/kotlin/src/main/resources/META-INF/LICENSE",
		"std/scala/src/main/resources/META-INF/LICENSE",
	} {
		if readText(rel) != rootLicense {
			t.Errorf("%s: license differs from root LICENSE", rel)
		}
	}

	compatMarker := fmt.Sprintf("Release: `%s`", version)
	if !strings.Contains(readText("spec/compatibility.md"), compatMarker) {
		t.Errorf("spec/compatibility.md missing %q", compatMarker)
	}
}

func mustMatch(t *testing.T, file, text string, re *regexp.Regexp) string {
	t.Helper()
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		t.Fatalf("%s: pattern %s not found", file, re)
	}
	return m[1]
}

func mustJSONVersion(t *testing.T, file, text string) string {
	t.Helper()
	var pkg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(text), &pkg); err != nil {
		t.Fatalf("%s: invalid JSON: %v", file, err)
	}
	if pkg.Version == "" {
		t.Fatalf("%s: missing version field", file)
	}
	return pkg.Version
}

func mustPomVersion(t *testing.T, file, text string) string {
	t.Helper()
	var pom struct {
		Version string `xml:"version"`
	}
	if err := xml.Unmarshal(bytes.TrimPrefix([]byte(text), []byte{0xEF, 0xBB, 0xBF}), &pom); err != nil {
		t.Fatalf("%s: invalid XML: %v", file, err)
	}
	if pom.Version == "" {
		t.Fatalf("%s: missing <version>", file)
	}
	return strings.TrimSpace(pom.Version)
}

func mustCsprojVersion(t *testing.T, file, text string) string {
	t.Helper()
	var proj struct {
		PropertyGroups []struct {
			Version string `xml:"Version"`
		} `xml:"PropertyGroup"`
	}
	if err := xml.Unmarshal(bytes.TrimPrefix([]byte(text), []byte{0xEF, 0xBB, 0xBF}), &proj); err != nil {
		t.Fatalf("%s: invalid XML: %v", file, err)
	}
	for _, pg := range proj.PropertyGroups {
		if v := strings.TrimSpace(pg.Version); v != "" {
			return v
		}
	}
	t.Fatalf("%s: missing <Version> in <PropertyGroup>", file)
	return ""
}

var tomlKVRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*=\s*"([^"]+)"`)

func mustTOMLSectionKey(t *testing.T, file, text, section, key string) string {
	t.Helper()
	current := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			current = strings.TrimSpace(line[1 : len(line)-1])
			continue
		}
		if current == section {
			if m := tomlKVRe.FindStringSubmatch(line); len(m) == 3 && m[1] == key {
				return m[2]
			}
		}
	}
	t.Fatalf("%s: [%s].%s not found", file, section, key)
	return ""
}

func mustCargoLockVersion(t *testing.T, file, text, pkgName string) string {
	t.Helper()
	var inPkg bool
	var name, ver string
	flush := func() string {
		if inPkg && name == pkgName && ver != "" {
			return ver
		}
		return ""
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "[[package]]" {
			if got := flush(); got != "" {
				return got
			}
			inPkg = true
			name, ver = "", ""
			continue
		}
		if strings.HasPrefix(line, "[") {
			if got := flush(); got != "" {
				return got
			}
			inPkg = false
			continue
		}
		if !inPkg {
			continue
		}
		if m := tomlKVRe.FindStringSubmatch(line); len(m) == 3 {
			switch m[1] {
			case "name":
				name = m[2]
			case "version":
				ver = m[2]
			}
		}
	}
	if got := flush(); got != "" {
		return got
	}
	t.Fatalf("%s: package %q version not found", file, pkgName)
	return ""
}
