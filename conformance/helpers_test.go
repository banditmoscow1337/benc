package conformance_test

import (
	"flag"
	"fmt"
	"go/ast"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/banditmoscow1337/benc/v2/cmd/generator/c"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/common"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/cpp"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/csharp"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/golang"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/java"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/javascript"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/kotlin"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/python"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/rust"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/scala"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/swift"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/typescript"
)

var strictToolchains = flag.Bool("strict", false, "fail instead of skipping when an external language toolchain is unavailable")

var (
	wirePrefixRe = regexp.MustCompile(`WIRE=([0-9a-fA-F]+)`)
	pureHexRe    = regexp.MustCompile(`^[0-9a-fA-F]+$`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repo root %s missing go.mod: %v", root, err)
	}
	return root
}

func goBinary(t *testing.T) string {
	t.Helper()
	if goroot := runtime.GOROOT(); goroot != "" {
		candidate := filepath.Join(goroot, "bin", "go")
		if runtime.GOOS == "windows" {
			candidate += ".exe"
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	path, err := exec.LookPath("go")
	if err != nil {
		if *strictToolchains || os.Getenv("CI") == "true" {
			t.Fatalf("required tool go unavailable: %v", err)
		}
		t.Skip("go toolchain unavailable")
	}
	return path
}

func requireTools(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			if *strictToolchains || os.Getenv("CI") == "true" {
				t.Fatalf("required toolchain %q unavailable: %v", name, err)
			}
			t.Skipf("%s unavailable (pass -strict or set CI=true to fail)", name)
		}
	}
}

func runCmd(t *testing.T, dir string, extraEnv []string, program string, args ...string) string {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	env := append(os.Environ(), "GOTOOLCHAIN=local")
	env = append(env, extraEnv...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s (dir=%s): %v\n%s", program, strings.Join(args, " "), dir, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

func extractWireHex(t *testing.T, out string) string {
	t.Helper()
	matches := wirePrefixRe.FindAllStringSubmatch(out, -1)
	if len(matches) > 0 {
		return strings.ToLower(matches[len(matches)-1][1])
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line != "" && pureHexRe.MatchString(line) {
			return strings.ToLower(line)
		}
	}
	t.Fatalf("no wire hex output found in:\n%s", out)
	return ""
}

func parseSource(t *testing.T, path string) *common.Context {
	t.Helper()
	ctx := common.NewContext(path)
	var err error
	switch filepath.Ext(path) {
	case ".go":
		err = golang.Parse(ctx)
	case ".c", ".h":
		err = c.Parse(ctx)
	case ".cpp", ".hpp":
		err = cpp.Parse(ctx)
	case ".js":
		err = javascript.Parse(ctx)
	case ".ts":
		err = typescript.Parse(ctx)
	case ".py":
		err = python.Parse(ctx)
	case ".rs":
		err = rust.Parse(ctx)
	case ".java":
		err = java.Parse(ctx)
	case ".kt":
		err = kotlin.Parse(ctx)
	case ".cs":
		err = csharp.Parse(ctx)
	case ".swift":
		err = swift.Parse(ctx)
	case ".scala":
		err = scala.Parse(ctx)
	default:
		t.Fatalf("unknown source extension %s", path)
	}
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if err = ctx.Validate(); err != nil {
		t.Fatalf("validate %s: %v", path, err)
	}
	return ctx
}

func newGenerator(ctx *common.Context, lang string) (common.Generator, error) {
	switch lang {
	case "go":
		return golang.New(ctx), nil
	case "c":
		return c.New(ctx), nil
	case "cpp":
		return cpp.New(ctx), nil
	case "js":
		return javascript.New(ctx), nil
	case "ts":
		return typescript.New(ctx), nil
	case "py":
		return python.New(ctx), nil
	case "rs":
		return rust.New(ctx), nil
	case "java":
		return java.New(ctx), nil
	case "kt":
		return kotlin.New(ctx), nil
	case "cs":
		return csharp.New(ctx), nil
	case "swift":
		return swift.New(ctx), nil
	case "scala":
		return scala.New(ctx), nil
	default:
		return nil, fmt.Errorf("unknown target language %q", lang)
	}
}

func generateTarget(t *testing.T, ctx *common.Context, lang string) {
	t.Helper()
	gen, err := newGenerator(ctx, lang)
	if err != nil {
		t.Fatal(err)
	}
	if err := gen.Generate(); err != nil {
		t.Fatalf("generate %s: %v", lang, err)
	}
	if err := gen.Tests(); err != nil {
		t.Fatalf("generate %s tests: %v", lang, err)
	}
}

func generateAllTargets(t *testing.T, ctx *common.Context) {
	t.Helper()
	for _, lang := range allLanguages {
		generateTarget(t, ctx, lang)
	}
}

func canonical(ctx *common.Context, e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		switch x.Name {
		case "byte":
			return "uint8"
		case "rune":
			return "int32"
		case "uintptr":
			return "uint"
		default:
			return x.Name
		}
	case *ast.ArrayType:
		if x.Len != nil {
			return "[" + ctx.ExprToString(x.Len) + "]" + canonical(ctx, x.Elt)
		}
		return "[]" + canonical(ctx, x.Elt)
	case *ast.MapType:
		return "map[" + canonical(ctx, x.Key) + "]" + canonical(ctx, x.Value)
	case *ast.StarExpr:
		return "*" + canonical(ctx, x.X)
	default:
		return ctx.ExprToString(e)
	}
}

func signature(ctx *common.Context) map[string][]string {
	result := map[string][]string{}
	for _, ts := range ctx.Types {
		if st, ok := ts.Type.(*ast.StructType); ok {
			for _, f := range st.Fields.List {
				if ctx.ShouldIgnoreField(f) {
					continue
				}
				for _, n := range f.Names {
					result[ts.Name.Name] = append(result[ts.Name.Name], n.Name+":"+canonical(ctx, f.Type))
				}
			}
			if len(st.Fields.List) == 0 {
				result[ts.Name.Name] = []string{}
			}
		} else {
			result[ts.Name.Name] = []string{canonical(ctx, ts.Type)}
		}
	}
	return result
}

var (
	refWireOnce sync.Once
	refWireHex  string
	refWireErr  error
)

func referenceWireHex(t *testing.T, root string) string {
	t.Helper()
	goBin := goBinary(t)
	refWireOnce.Do(func() {
		dir, err := os.MkdirTemp("", "benc-ref-wire-*")
		if err != nil {
			refWireErr = err
			return
		}
		defer os.RemoveAll(dir)

		modelBytes, err := os.ReadFile(filepath.Join(root, "testdata", "conformance", "sources", "model.go"))
		if err != nil {
			refWireErr = err
			return
		}
		modelPath := filepath.Join(dir, "model.go")
		if err := os.WriteFile(modelPath, modelBytes, 0o644); err != nil {
			refWireErr = err
			return
		}
		ctx := common.NewContext(modelPath)
		if err := golang.Parse(ctx); err != nil {
			refWireErr = err
			return
		}
		if err := ctx.Validate(); err != nil {
			refWireErr = err
			return
		}
		gen := golang.New(ctx)
		if err := gen.Generate(); err != nil {
			refWireErr = err
			return
		}
		if err := gen.Tests(); err != nil {
			refWireErr = err
			return
		}

		goDir := filepath.Join(dir, "gopkg")
		if err := os.MkdirAll(goDir, 0o755); err != nil {
			refWireErr = err
			return
		}
		for _, pair := range [][2]string{
			{modelPath, filepath.Join(goDir, "model.go")},
			{filepath.Join(dir, "model_benc.go"), filepath.Join(goDir, "model_benc.go")},
			{filepath.Join(dir, "model_benc_test.go"), filepath.Join(goDir, "model_benc_test.go")},
			{filepath.Join(root, "testdata", "conformance", "values", "value_test.go"), filepath.Join(goDir, "value_test.go")},
		} {
			data, err := os.ReadFile(pair[0])
			if err != nil {
				refWireErr = err
				return
			}
			if err := os.WriteFile(pair[1], data, 0o644); err != nil {
				refWireErr = err
				return
			}
		}
		goMod := fmt.Sprintf("module generated\n\ngo 1.26.0\n\nrequire github.com/banditmoscow1337/benc/v2 v2.0.0\n\nreplace github.com/banditmoscow1337/benc/v2 => %s\n", root)
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
			refWireErr = err
			return
		}
		cmd := exec.Command(goBin, "test", "-mod=mod", "-run", "TestWireValue", "-v", "./gopkg")
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		out, err := cmd.CombinedOutput()
		if err != nil {
			refWireErr = fmt.Errorf("compute Go reference wire: %v\n%s", err, out)
			return
		}
		matches := wirePrefixRe.FindAllStringSubmatch(string(out), -1)
		if len(matches) == 0 {
			refWireErr = fmt.Errorf("Go reference emitted no WIRE= line:\n%s", out)
			return
		}
		refWireHex = strings.ToLower(matches[len(matches)-1][1])
	})
	if refWireErr != nil {
		t.Fatal(refWireErr)
	}
	return refWireHex
}

// gradleJavaEnv prefers JDK 21 (or 17) on macOS when available because Kotlin
// 1.9.21's JavaVersion.parse crashes on newer 5-component JDK versions (e.g. 27.0.1.0.3).
func gradleJavaEnv() []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	for _, ver := range []string{"21", "17"} {
		out, err := exec.Command("/usr/libexec/java_home", "-v", ver).Output()
		if err == nil {
			if home := strings.TrimSpace(string(out)); home != "" {
				return []string{"JAVA_HOME=" + home}
			}
		}
	}
	return nil
}
