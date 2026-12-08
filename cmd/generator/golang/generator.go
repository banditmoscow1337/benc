// Package golang implements the Go source parser and wire-v1 Go code generator for benc.
package golang

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/banditmoscow1337/astgen"
	"github.com/banditmoscow1337/astgen/goemit"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/common"
)

// Spec returns the goemit.GoSpec implementation for benc's Go code generator.
// It can be composed directly inside an astgen.Pipeline alongside other Go
// generators such as ggdb.
func Spec() goemit.GoSpec {
	return SpecWithOptions(common.Options{})
}

// SpecWithOptions returns the goemit.GoSpec implementation configured with opts.
func SpecWithOptions(opts common.Options) goemit.GoSpec {
	opts.AllowGoTypes = true
	return &goSpec{opts: opts}
}

// Generator returns benc's Go generator as an astgen.Generator (also implementing
// astgen.TestGenerator).
func Generator() astgen.Generator {
	return GeneratorWithOptions(common.Options{})
}

// GeneratorWithOptions returns benc's Go generator configured with opts.
func GeneratorWithOptions(opts common.Options) astgen.Generator {
	return goemit.New(SpecWithOptions(opts))
}

// New returns a legacy common.Generator bound to ctx for backwards compatibility
// with existing callers and conformance tests.
func New(ctx *common.Context) common.Generator {
	return &legacyGenerator{ctx: ctx}
}

type legacyGenerator struct {
	ctx *common.Context
}

func (l *legacyGenerator) generator() astgen.Generator {
	return GeneratorWithOptions(common.Options{IgnoreUnsupported: l.ctx.IgnoreUnsupported})
}

func (l *legacyGenerator) Generate() error {
	gen := l.generator()
	if err := gen.Validate(l.ctx.Context); err != nil {
		return err
	}
	if l.ctx.Output != nil {
		return gen.Generate(l.ctx.Context, l.ctx.Output)
	}
	out := astgen.NewOutput()
	if err := gen.Generate(l.ctx.Context, out); err != nil {
		return err
	}
	return out.Flush(l.ctx.OutputDir)
}

func (l *legacyGenerator) Tests() error {
	tg := l.generator().(astgen.TestGenerator)
	if l.ctx.Output != nil {
		return tg.GenerateTests(l.ctx.Context, l.ctx.Output)
	}
	out := astgen.NewOutput()
	if err := tg.GenerateTests(l.ctx.Context, out); err != nil {
		return err
	}
	return out.Flush(l.ctx.OutputDir)
}

type goSpec struct {
	opts common.Options
}

func (*goSpec) Name() string   { return "benc" }
func (*goSpec) Suffix() string { return "benc" }

func (s *goSpec) Validate(ctx *astgen.Context) error {
	return common.WrapContextWithOptions(ctx, nil, s.opts).Validate()
}

func (s *goSpec) Imports(ctx *astgen.Context) []goemit.Import {
	g := &emitter{Context: common.WrapContextWithOptions(ctx, nil, s.opts)}
	var imports []goemit.Import
	if g.usesTimeType() {
		imports = append(imports, goemit.Import{Path: "time"})
	}
	imports = append(imports, goemit.Import{Alias: "bstd", Path: "github.com/banditmoscow1337/benc/v2/std/golang"})
	return imports
}

func (s *goSpec) GenerateBody(ctx *astgen.Context, w *goemit.Writer) error {
	g := &emitter{Context: common.WrapContextWithOptions(ctx, nil, s.opts), w: w}
	if g.usesTimeType() {
		g.printf("var _ time.Time\n\n")
	}
	if filepath.Ext(g.InputFile) != ".go" {
		for _, ts := range g.Types {
			if _, ok := ts.Type.(*ast.StructType); ok {
				g.printf("type %s struct {\n", ts.Name.Name)
				for _, f := range g.GetSupportedFields(ts) {
					for _, n := range f.Names {
						g.printf("%s %s\n", n.Name, g.ExprToString(f.Type))
					}
				}
				g.printf("}\n\n")
			} else {
				g.printf("type %s %s\n\n", ts.Name.Name, g.ExprToString(ts.Type))
			}
		}
	}

	for _, ts := range g.Types {
		if err := g.generateGoMethods(ts); err != nil {
			return fmt.Errorf("generating methods for %s: %w", ts.Name.Name, err)
		}
	}
	return nil
}

func (*goSpec) TestImports(*astgen.Context) []goemit.Import {
	return []goemit.Import{
		{Path: "math/rand"},
		{Path: "testing"},
		{Path: "time"},
		{Alias: "gen", Path: "github.com/banditmoscow1337/astgen"},
	}
}

func (s *goSpec) GenerateGeneralTest(ctx *astgen.Context, w *goemit.Writer) error {
	g := &emitter{Context: common.WrapContextWithOptions(ctx, nil, s.opts), w: w}
	for _, ts := range g.Types {
		g.generateGoTestGenerator(ts)
		g.generateGoTestComparer(ts)
	}

	var topLevelStruct *ast.TypeSpec
	for _, ts := range g.Types {
		if _, ok := ts.Type.(*ast.StructType); ok {
			if topLevelStruct == nil {
				topLevelStruct = ts
			}
		}
	}
	if topLevelStruct != nil {
		g.generateGoTestMain(topLevelStruct)
	}
	return nil
}

func (s *goSpec) GenerateBenchmarks(ctx *astgen.Context, w *goemit.Writer) error {
	g := &emitter{Context: common.WrapContextWithOptions(ctx, nil, s.opts), w: w}
	for _, ts := range g.Types {
		g.generateGoBenchmarks(ts)
	}
	return nil
}

type emitter struct {
	*common.Context
	w *goemit.Writer
}

func (g *emitter) printf(format string, args ...any) {
	g.w.Printf(format, args...)
}

func (g *emitter) generateGoMethods(ts *ast.TypeSpec) error {
	switch ts.Type.(type) {
	case *ast.StructType:
		return g.generateGoStructMethods(ts)
	case *ast.MapType:
		return g.generateGoMapAliasMethods(ts)
	}
	return nil
}

func (g *emitter) generateGoStructMethods(ts *ast.TypeSpec) error {
	name := ts.Name.Name
	receiver := "v"
	supportedFields := g.GetSupportedFields(ts)

	g.printf("// Size returns the exact wire-v1 encoded byte length of %s.\n", receiver)
	g.printf("func (%s *%s) Size() (s int) {\n", receiver, name)
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			g.printf("\ts += %s\n", g.getGoSizeExpr(field.Type, fmt.Sprintf("%s.%s", receiver, fName.Name)))
		}
	}
	g.printf("\treturn\n}\n\n")

	g.printf("// Marshal encodes %s in wire-v1 format into b starting at offset tn and returns the new offset.\n", receiver)
	g.printf("func (%s *%s) Marshal(tn int, b []byte) (n int) {\n\tn = tn\n", receiver, name)
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			g.printf("\tn = %s\n", g.getGoMarshalExpr(field.Type, "n", "b", fmt.Sprintf("%s.%s", receiver, fName.Name)))
		}
	}
	g.printf("\treturn n\n}\n\n")

	g.printf("// Unmarshal decodes %s in wire-v1 format from b starting at offset tn, returning the new offset or 0 on error.\n", receiver)
	g.printf("func (%s *%s) Unmarshal(tn int, b []byte) (n int, err error) {\n\tn = tn\n", receiver, name)
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			g.printf("\tif %s; err != nil {\n\t\treturn 0, err\n\t}\n", g.getGoUnmarshalExpr(field.Type, "n", "b", fmt.Sprintf("%s.%s", receiver, fName.Name)))
		}
	}
	g.printf("\treturn n, nil\n}\n\n")
	return nil
}

func (g *emitter) generateGoMapAliasMethods(ts *ast.TypeSpec) error {
	name := ts.Name.Name
	receiver := "v"
	mapType := ts.Type.(*ast.MapType)

	if g.IsUnsupportedType(mapType) {
		return nil
	}

	g.printf("// Size returns the exact wire-v1 encoded byte length of %s.\n", receiver)
	g.printf("func (%s *%s) Size() (s int) {\n", receiver, name)
	g.printf("\ts += %s\n", g.getGoSizeExpr(mapType, "(*"+receiver+")"))
	g.printf("\treturn\n}\n\n")

	g.printf("// Marshal encodes %s in wire-v1 format into b starting at offset tn and returns the new offset.\n", receiver)
	g.printf("func (%s *%s) Marshal(tn int, b []byte) (n int) {\n\tn = tn\n", receiver, name)
	g.printf("\tn = %s\n", g.getGoMarshalExpr(mapType, "n", "b", "(*"+receiver+")"))
	g.printf("\treturn n\n}\n\n")

	g.printf("// Unmarshal decodes %s in wire-v1 format from b starting at offset tn, returning the new offset or 0 on error.\n", receiver)
	g.printf("func (%s *%s) Unmarshal(tn int, b []byte) (n int, err error) {\n\tn = tn\n", receiver, name)
	g.printf("\tif %s; err != nil {\n\t\treturn 0, err\n\t}\n", g.getGoUnmarshalExpr(mapType, "n", "b", "(*"+receiver+")"))
	g.printf("\treturn n, nil\n}\n\n")
	return nil
}

func (g *emitter) generateGoTestGenerator(ts *ast.TypeSpec) {
	name := ts.Name.Name
	g.printf("func Generate%s(r *rand.Rand, depth int) %s {\n", name, name)
	g.printf("\tif depth <= 0 { return *new(%s) }\n", name)
	switch ts.Type.(type) {
	case *ast.StructType:
		g.printf("\treturn %s{\n", name)
		for _, field := range g.GetSupportedFields(ts) {
			if g.IsUnsupportedType(field.Type) {
				continue
			}
			for _, fName := range field.Names {
				g.printf("\t\t%s: %s,\n", fName.Name, g.getGoTestGenerateExpr(field.Type, "r", "depth-1"))
			}
		}
		g.printf("\t}\n")
	case *ast.MapType, *ast.ArrayType:
		if g.IsUnsupportedType(ts.Type) {
			g.printf("\treturn nil\n")
		} else {
			g.printf("\treturn %s\n", g.getGoTestGenerateExpr(ts.Type, "r", "depth-1"))
		}
	default:
		g.printf("\treturn %s\n", g.getGoTestGenerateExpr(ts.Type, "r", "depth-1"))
	}
	g.printf("}\n\n")
}

func (g *emitter) generateGoTestComparer(ts *ast.TypeSpec) {
	name := ts.Name.Name
	g.printf("func Compare%s(a, b %s) error {\n", name, name)
	switch t := ts.Type.(type) {
	case *ast.StructType:
		for _, field := range g.GetSupportedFields(ts) {
			if g.IsUnsupportedType(field.Type) {
				continue
			}
			for _, fName := range field.Names {
				g.printf("\tif err := gen.CompareField(%q, %s); err != nil {\n\t\treturn err\n\t}\n", fName.Name, g.getGoTestCompareExpr(field.Type, "a."+fName.Name, "b."+fName.Name))
			}
		}
		g.printf("\treturn nil\n")
	default:
		if g.IsUnsupportedType(t) {
			g.printf("\treturn nil\n")
		} else {
			g.printf("\treturn %s\n", g.getGoTestCompareExpr(t, "a", "b"))
		}
	}
	g.printf("}\n\n")
}

func (g *emitter) generateGoTestMain(ts *ast.TypeSpec) {
	name := ts.Name.Name
	g.printf("func Test%s(t *testing.T) {\n", name)
	g.printf("\tr := rand.New(rand.NewSource(time.Now().UnixNano()))\n")
	g.printf("\toriginal := Generate%s(r, gen.MaxDepth)\n\n", name)
	g.printf("\ts := original.Size()\n")
	g.printf("\tbuf := make([]byte, s)\n")
	g.printf("\tn := original.Marshal(0, buf)\n\n")
	g.printf("\tif n != s {\n")
	g.printf("\t\tt.Fatalf(\"Marshal size mismatch: expected %%d, got %%d\", s, n)\n")
	g.printf("\t}\n\n")
	g.printf("\tvar copy %s\n", name)
	g.printf("\tbytesRead, err := copy.Unmarshal(0, buf)\n")
	g.printf("\tif err != nil {\n")
	g.printf("\t\tt.Fatalf(\"Unmarshal failed: %%v\", err)\n")
	g.printf("\t}\n")
	g.printf("\tif bytesRead != s {\n")
	g.printf("\t\tt.Fatalf(\"Unmarshal bytes read mismatch: expected %%d, got %%d\", s, bytesRead)\n")
	g.printf("\t}\n\n")
	g.printf("\tif err := Compare%s(original, copy); err != nil {\n", name)
	g.printf("\t\tt.Fatalf(\"Comparison failed: %%v\\nOriginal: %%#v\\nCopy: %%#v\", err, original, copy)\n")
	g.printf("\t}\n")
	g.printf("}\n\n")
}

func (g *emitter) generateGoBenchmarks(ts *ast.TypeSpec) {
	name := ts.Name.Name
	g.printf("func Benchmark%sSize(b *testing.B) {\n", name)
	g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
	g.printf("\tb.ReportAllocs()\n\tb.ResetTimer()\n\tvar sink int\n")
	g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tsink += v.Size()\n\t}\n\t_ = sink\n}\n\n")

	g.printf("func Benchmark%sMarshal(b *testing.B) {\n", name)
	g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
	g.printf("\tbuf := make([]byte, v.Size())\n\tb.ReportAllocs()\n\tb.ResetTimer()\n")
	g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tif n := v.Marshal(0, buf); n != len(buf) {\n\t\t\tb.Fatal(n, len(buf))\n\t\t}\n\t}\n}\n\n")

	g.printf("func Benchmark%sUnmarshal(b *testing.B) {\n", name)
	g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
	g.printf("\tbuf := make([]byte, v.Size())\n\tv.Marshal(0, buf)\n\tvar out %s\n", name)
	g.printf("\tb.ReportAllocs()\n\tb.ResetTimer()\n")
	g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tn, err := out.Unmarshal(0, buf)\n\t\tif err != nil || n != len(buf) {\n\t\t\tb.Fatal(n, err)\n\t\t}\n\t}\n}\n\n")
}

func (g *emitter) usesTimeType() bool {
	for _, ts := range g.Types {
		var types []ast.Expr
		switch t := ts.Type.(type) {
		case *ast.StructType:
			for _, field := range g.GetSupportedFields(ts) {
				if !g.IsUnsupportedType(field.Type) {
					types = append(types, field.Type)
				}
			}
		case *ast.MapType:
			if !g.IsUnsupportedType(t) {
				types = append(types, t)
			}
		}
		for _, expr := range types {
			found := false
			ast.Inspect(expr, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && g.ExprToString(sel) == "time.Time" {
					found = true
					return false
				}
				return !found
			})
			if found {
				return true
			}
		}
	}
	return false
}

func (g *emitter) fixedWireSize(expr ast.Expr, seen map[string]bool) (int, bool) {
	switch t := expr.(type) {
	case *ast.Ident:
		if ts, ok := g.TypeSpecs[t.Name]; ok {
			if seen[t.Name] {
				return 0, false
			}
			next := make(map[string]bool, len(seen)+1)
			for k := range seen {
				next[k] = true
			}
			next[t.Name] = true
			return g.fixedWireSize(ts.Type, next)
		}
		switch t.Name {
		case "bool", "byte", "uint8", "int8":
			return 1, true
		case "int16", "uint16":
			return 2, true
		case "int32", "uint32", "float32", "rune":
			return 4, true
		case "int64", "uint64", "float64":
			return 8, true
		default:
			return 0, false
		}
	case *ast.SelectorExpr:
		if g.ExprToString(t) == "time.Time" {
			return 8, true
		}
		return 0, false
	case *ast.ArrayType:
		if t.Len == nil {
			return 0, false
		}
		count, err := strconv.Atoi(g.ExprToString(t.Len))
		if err != nil {
			return 0, false
		}
		eltSz, ok := g.fixedWireSize(t.Elt, seen)
		if !ok {
			return 0, false
		}
		return count * eltSz, true
	case *ast.StructType:
		if t.Fields == nil {
			return 0, true
		}
		total := 0
		for _, f := range t.Fields.List {
			if g.ShouldIgnoreField(f) || g.IsUnsupportedType(f.Type) {
				continue
			}
			sz, ok := g.fixedWireSize(f.Type, seen)
			if !ok {
				return 0, false
			}
			count := len(f.Names)
			if count == 0 {
				count = 1
			}
			total += count * sz
		}
		return total, true
	default:
		return 0, false
	}
}

func (g *emitter) isGoByteExpr(expr ast.Expr) bool {
	return g.getTypeInfo(expr).TypeName == "byte"
}

func (g *emitter) getGoSizeExpr(expr ast.Expr, varName string) string {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		return fmt.Sprintf("%s.Size()", varName)
	}

	switch t := expr.(type) {
	case *ast.Ident:
		info := g.getTypeInfo(t)
		if info.TypeName == "byte" {
			return "bstd.SizeByte()"
		}
		return fmt.Sprintf("%s(%s)", info.Sizer, varName)
	case *ast.StarExpr:
		return fmt.Sprintf("bstd.SizePointer(%s, %s)", varName, g.getGoSizeFunc(t.X))
	case *ast.SelectorExpr:
		if typeName == "time.Time" {
			return "bstd.SizeTime()"
		}
		return fmt.Sprintf("%s.Size()", varName)
	case *ast.ArrayType:
		if t.Len != nil {
			lenStr := g.ExprToString(t.Len)
			if g.isGoByteExpr(t.Elt) {
				return fmt.Sprintf("bstd.SizeByteArray(%s)", lenStr)
			}
			return fmt.Sprintf("bstd.SizeArray(%s[:], %s)", varName, g.getGoSizeFunc(t.Elt))
		}
		if g.isGoByteExpr(t.Elt) {
			return fmt.Sprintf("bstd.SizeBytes(%s)", varName)
		}
		if eltSz, ok := g.fixedWireSize(t.Elt, map[string]bool{}); ok {
			return fmt.Sprintf("bstd.SizeFixedSlice(%s, %d)", varName, eltSz)
		}
		return fmt.Sprintf("bstd.SizeSlice(%s, %s)", varName, g.getGoSizeFunc(t.Elt))
	case *ast.MapType:
		return fmt.Sprintf("bstd.SizeMapFn(%s, %s, %s)", varName, g.getGoSizeFunc(t.Key), g.getGoSizeFunc(t.Value))
	default:
		return "0"
	}
}

func (g *emitter) getGoSizeFunc(expr ast.Expr) string {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; !ok {
		switch t := expr.(type) {
		case *ast.Ident:
			info := g.getTypeInfo(t)
			if info.TypeName != "byte" {
				return info.Sizer
			}
		case *ast.ArrayType:
			if t.Len == nil && g.isGoByteExpr(t.Elt) {
				return "bstd.SizeBytes"
			}
		}
	}
	return fmt.Sprintf("func(v %s) int { return %s }", typeName, g.getGoSizeExpr(expr, "v"))
}

func (g *emitter) getGoMarshalExpr(expr ast.Expr, n, buf, varName string) string {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		return fmt.Sprintf("%s.Marshal(%s, %s)", varName, n, buf)
	}

	switch t := expr.(type) {
	case *ast.Ident:
		return fmt.Sprintf("%s(%s, %s, %s)", g.getTypeInfo(t).Marshaler, n, buf, varName)
	case *ast.StarExpr:
		return fmt.Sprintf("bstd.MarshalPointer(%s, %s, %s, %s)", n, buf, varName, g.getGoMarshalFunc(t.X))
	case *ast.SelectorExpr:
		if typeName == "time.Time" {
			return fmt.Sprintf("bstd.MarshalTime(%s, %s, %s)", n, buf, varName)
		}
		return fmt.Sprintf("%s.Marshal(%s, %s)", varName, n, buf)
	case *ast.ArrayType:
		if t.Len != nil {
			if g.isGoByteExpr(t.Elt) {
				return fmt.Sprintf("bstd.MarshalByteArray(%s, %s, %s[:])", n, buf, varName)
			}
			return fmt.Sprintf("bstd.MarshalArray(%s, %s, %s[:], %s)", n, buf, varName, g.getGoMarshalFunc(t.Elt))
		}
		if g.isGoByteExpr(t.Elt) {
			return fmt.Sprintf("bstd.MarshalBytes(%s, %s, %s)", n, buf, varName)
		}
		return fmt.Sprintf("bstd.MarshalSlice(%s, %s, %s, %s)", n, buf, varName, g.getGoMarshalFunc(t.Elt))
	case *ast.MapType:
		return fmt.Sprintf("bstd.MarshalMap(%s, %s, %s, %s, %s)", n, buf, varName, g.getGoMarshalFunc(t.Key), g.getGoMarshalFunc(t.Value))
	default:
		return n
	}
}

func (g *emitter) getGoMarshalFunc(expr ast.Expr) string {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; !ok {
		switch t := expr.(type) {
		case *ast.Ident:
			return g.getTypeInfo(t).Marshaler
		case *ast.SelectorExpr:
			if typeName == "time.Time" {
				return "bstd.MarshalTime"
			}
		case *ast.ArrayType:
			if t.Len == nil && g.isGoByteExpr(t.Elt) {
				return "bstd.MarshalBytes"
			}
		}
	}
	return fmt.Sprintf("func(n int, b []byte, v %s) int { return %s }", typeName, g.getGoMarshalExpr(expr, "n", "b", "v"))
}

func (g *emitter) usesPointerUnmarshal(expr ast.Expr) bool {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		return true
	}
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		return typeName != "time.Time"
	case *ast.ArrayType:
		return t.Len != nil
	default:
		return false
	}
}

func (g *emitter) getGoUnmarshalValueCall(expr ast.Expr, n, buf string) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return fmt.Sprintf("%s(%s, %s)", g.getTypeInfo(t).Unmarshaler, n, buf)
	case *ast.SelectorExpr:
		return fmt.Sprintf("bstd.UnmarshalTime(%s, %s)", n, buf)
	case *ast.StarExpr:
		eltType := g.ExprToString(t.X)
		if g.usesPointerUnmarshal(t.X) {
			return fmt.Sprintf("bstd.UnmarshalPointerPtrFn[%s](%s, %s, %s)", eltType, n, buf, g.getGoUnmarshalFunc(t.X))
		}
		return fmt.Sprintf("bstd.UnmarshalPointerFn[%s](%s, %s, %s)", eltType, n, buf, g.getGoUnmarshalFunc(t.X))
	case *ast.ArrayType:
		if g.isGoByteExpr(t.Elt) {
			return fmt.Sprintf("bstd.UnmarshalBytesCopied(%s, %s)", n, buf)
		}
		eltType := g.ExprToString(t.Elt)
		if g.usesPointerUnmarshal(t.Elt) {
			return fmt.Sprintf("bstd.UnmarshalSlicePtrFn[%s](%s, %s, %s)", eltType, n, buf, g.getGoUnmarshalFunc(t.Elt))
		}
		return fmt.Sprintf("bstd.UnmarshalSliceFn[%s](%s, %s, %s)", eltType, n, buf, g.getGoUnmarshalFunc(t.Elt))
	case *ast.MapType:
		keyType := g.ExprToString(t.Key)
		valType := g.ExprToString(t.Value)
		kPtr := g.usesPointerUnmarshal(t.Key)
		vPtr := g.usesPointerUnmarshal(t.Value)
		fn := "bstd.UnmarshalMapFn"
		switch {
		case !kPtr && vPtr:
			fn = "bstd.UnmarshalMapValPtrFn"
		case kPtr && !vPtr:
			fn = "bstd.UnmarshalMapKeyPtrFn"
		case kPtr && vPtr:
			fn = "bstd.UnmarshalMapPtrFn"
		}
		return fmt.Sprintf("%s[%s, %s](%s, %s, %s, %s)", fn, keyType, valType, n, buf, g.getGoUnmarshalFunc(t.Key), g.getGoUnmarshalFunc(t.Value))
	default:
		return fmt.Sprintf("%s(%s, %s)", g.getTypeInfo(expr).Unmarshaler, n, buf)
	}
}

func (g *emitter) getGoUnmarshalArrayCall(t *ast.ArrayType, n, buf, varName string) string {
	if g.isGoByteExpr(t.Elt) {
		return fmt.Sprintf("bstd.UnmarshalByteArray(%s, %s, %s[:])", n, buf, varName)
	}
	eltType := g.ExprToString(t.Elt)
	if g.usesPointerUnmarshal(t.Elt) {
		return fmt.Sprintf("bstd.UnmarshalArrayPtrFn[%s](%s, %s, %s[:], %s)", eltType, n, buf, varName, g.getGoUnmarshalFunc(t.Elt))
	}
	return fmt.Sprintf("bstd.UnmarshalArrayFn[%s](%s, %s, %s[:], %s)", eltType, n, buf, varName, g.getGoUnmarshalFunc(t.Elt))
}

func (g *emitter) getGoUnmarshalExpr(expr ast.Expr, n, buf, varName string) string {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		return fmt.Sprintf("n, err = %s.Unmarshal(%s, %s)", varName, n, buf)
	}
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		if typeName != "time.Time" {
			return fmt.Sprintf("n, err = %s.Unmarshal(%s, %s)", varName, n, buf)
		}
	case *ast.ArrayType:
		if t.Len != nil {
			return fmt.Sprintf("n, err = %s", g.getGoUnmarshalArrayCall(t, n, buf, varName))
		}
	}
	return fmt.Sprintf("n, %s, err = %s", varName, g.getGoUnmarshalValueCall(expr, n, buf))
}

func (g *emitter) getGoUnmarshalFunc(expr ast.Expr) string {
	typeName := g.ExprToString(expr)
	if g.usesPointerUnmarshal(expr) {
		if arr, ok := expr.(*ast.ArrayType); ok && arr.Len != nil {
			return fmt.Sprintf("func(n int, b []byte, v *%s) (int, error) { return %s }", typeName, g.getGoUnmarshalArrayCall(arr, "n", "b", "(*v)"))
		}
		return fmt.Sprintf("func(n int, b []byte, v *%s) (int, error) { return v.Unmarshal(n, b) }", typeName)
	}

	switch t := expr.(type) {
	case *ast.Ident:
		return g.getTypeInfo(t).Unmarshaler
	case *ast.SelectorExpr:
		if typeName == "time.Time" {
			return "bstd.UnmarshalTime"
		}
	case *ast.ArrayType:
		if t.Len == nil && g.isGoByteExpr(t.Elt) {
			return "bstd.UnmarshalBytesCopied"
		}
	}
	return fmt.Sprintf("func(n int, b []byte) (int, %s, error) { return %s }", typeName, g.getGoUnmarshalValueCall(expr, "n", "b"))
}

type typeGenInfo struct {
	TypeName    string
	Sizer       string
	Marshaler   string
	Unmarshaler string
}

func (g *emitter) getTypeInfo(expr ast.Expr) typeGenInfo {
	typeName := g.ExprToString(expr)
	switch t := expr.(type) {
	case *ast.Ident:
		if _, ok := g.TypeSpecs[t.Name]; ok {
			return typeGenInfo{TypeName: t.Name}
		}
		title := capitalize(t.Name)
		if t.Name == "byte" || t.Name == "uint8" {
			title, typeName = "Byte", "byte"
		} else if t.Name == "rune" {
			title, typeName = "Int32", "rune"
		}
		return typeGenInfo{
			TypeName:    typeName,
			Sizer:       "bstd.Size" + title,
			Marshaler:   "bstd.Marshal" + title,
			Unmarshaler: "bstd.Unmarshal" + title,
		}
	default:
		return typeGenInfo{TypeName: typeName}
	}
}

func capitalize(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (g *emitter) getGoTestGeneratorFunc(expr ast.Expr) string {
	if _, ok := g.TypeSpecs[g.ExprToString(expr)]; ok {
		return "Generate" + g.ExprToString(expr)
	}
	switch t := expr.(type) {
	case *ast.Ident:
		name := g.getTypeInfo(t).TypeName
		if name == "rune" {
			return "gen.GenerateInt32"
		}
		if name == "uintptr" {
			return "func(r *rand.Rand, d int) uintptr { return uintptr(gen.GenerateUint(r, d)) }"
		}
		return "gen.Generate" + capitalize(name)
	case *ast.SelectorExpr:
		if g.ExprToString(t) == "time.Time" {
			return "gen.GenerateTime"
		}
	case *ast.ArrayType:
		if t.Len != nil {
			name := g.ExprToString(expr)
			return fmt.Sprintf("func(r *rand.Rand, d int) %s { var v %s; for i := range v { v[i] = %s }; return v }", name, name, g.getGoTestGenerateExpr(t.Elt, "r", "d"))
		}
	}
	return fmt.Sprintf("func(r *rand.Rand, d int) %s { return %s }", g.ExprToString(expr), g.getGoTestGenerateExpr(expr, "r", "d"))
}

func (g *emitter) getGoTestGenerateExpr(expr ast.Expr, r, d string) string {
	if _, ok := g.TypeSpecs[g.ExprToString(expr)]; ok {
		return fmt.Sprintf("Generate%s(%s, %s)", g.ExprToString(expr), r, d)
	}
	switch t := expr.(type) {
	case *ast.Ident:
		if t.Name == "uintptr" {
			return fmt.Sprintf("uintptr(gen.GenerateUint(%s, %s))", r, d)
		}
		return fmt.Sprintf("%s(%s, %s)", g.getGoTestGeneratorFunc(expr), r, d)
	case *ast.StarExpr:
		return fmt.Sprintf("gen.GeneratePointer(%s, %s, %s)", r, d, g.getGoTestGeneratorFunc(t.X))
	case *ast.ArrayType:
		if t.Len != nil {
			return fmt.Sprintf("(%s)(%s, %s)", g.getGoTestGeneratorFunc(expr), r, d)
		}
		return fmt.Sprintf("gen.GenerateSlice(%s, %s, %s)", r, d, g.getGoTestGeneratorFunc(t.Elt))
	case *ast.MapType:
		return fmt.Sprintf("gen.GenerateMap(%s, %s, %s, %s)", r, d, g.getGoTestGeneratorFunc(t.Key), g.getGoTestGeneratorFunc(t.Value))
	default:
		return fmt.Sprintf("%s(%s, %s)", g.getGoTestGeneratorFunc(expr), r, d)
	}
}

func (g *emitter) getGoTestComparerFunc(expr ast.Expr) string {
	if _, ok := g.TypeSpecs[g.ExprToString(expr)]; ok {
		return "Compare" + g.ExprToString(expr)
	}
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		if g.ExprToString(expr) == "time.Time" {
			return "gen.CompareTime"
		}
		return fmt.Sprintf("gen.ComparePrimitive[%s]", g.ExprToString(expr))
	case *ast.Ident:
		return fmt.Sprintf("gen.ComparePrimitive[%s]", g.ExprToString(expr))
	default:
		name := g.ExprToString(t)
		return fmt.Sprintf("func(a, b %s) error { return %s }", name, g.getGoTestCompareExpr(expr, "a", "b"))
	}
}

func (g *emitter) getGoTestCompareExpr(expr ast.Expr, a, b string) string {
	if _, ok := g.TypeSpecs[g.ExprToString(expr)]; ok {
		return fmt.Sprintf("Compare%s(%s, %s)", g.ExprToString(expr), a, b)
	}
	switch t := expr.(type) {
	case *ast.SelectorExpr:
		if g.ExprToString(t) == "time.Time" {
			return fmt.Sprintf("gen.CompareTime(%s, %s)", a, b)
		}
		return fmt.Sprintf("gen.ComparePrimitive(%s, %s)", a, b)
	case *ast.StarExpr:
		return fmt.Sprintf("gen.ComparePointer(%s, %s, %s)", a, b, g.getGoTestComparerFunc(t.X))
	case *ast.ArrayType:
		if t.Len != nil {
			return fmt.Sprintf("gen.CompareSlice(%s[:], %s[:], %s)", a, b, g.getGoTestComparerFunc(t.Elt))
		}
		return fmt.Sprintf("gen.CompareSlice(%s, %s, %s)", a, b, g.getGoTestComparerFunc(t.Elt))
	case *ast.MapType:
		comparer := "gen.CompareMap"
		if _, ok := t.Key.(*ast.StarExpr); ok {
			comparer = "gen.ComparePointerKeyMap"
		}
		return fmt.Sprintf("%s(%s, %s, %s)", comparer, a, b, g.getGoTestComparerFunc(t.Value))
	default:
		return fmt.Sprintf("gen.ComparePrimitive(%s, %s)", a, b)
	}
}