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
		{Alias: "bstd", Path: "github.com/banditmoscow1337/benc/v2/std/golang"},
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
	w   *goemit.Writer
	seq int
}

func (g *emitter) nextSeq() int {
	g.seq++
	return g.seq
}

func (g *emitter) printf(format string, args ...any) {
	g.w.Printf(format, args...)
}

type unmarshalMode struct {
	zeroCopy  bool
	reuse     bool
	withDepth bool
}

var allUnmarshalModes = []unmarshalMode{
	{zeroCopy: false, reuse: false, withDepth: false},
	{zeroCopy: false, reuse: false, withDepth: true},
	{zeroCopy: true, reuse: false, withDepth: false},
	{zeroCopy: true, reuse: false, withDepth: true},
	{zeroCopy: false, reuse: true, withDepth: false},
	{zeroCopy: false, reuse: true, withDepth: true},
	{zeroCopy: true, reuse: true, withDepth: false},
	{zeroCopy: true, reuse: true, withDepth: true},
}

func (m unmarshalMode) name() string {
	var b strings.Builder
	b.WriteString("Unmarshal")
	if m.zeroCopy {
		b.WriteString("ZeroCopy")
	}
	if m.reuse {
		b.WriteString("Reuse")
	}
	if m.withDepth {
		b.WriteString("WithDepth")
	}
	return b.String()
}

func (m unmarshalMode) depthName() string {
	d := m
	d.withDepth = true
	return d.name()
}

func (m unmarshalMode) docComment() string {
	name := m.name()
	var b strings.Builder
	switch {
	case m.zeroCopy && m.reuse:
		fmt.Fprintf(&b, "// %s decodes v in wire-v1 format from b starting at offset tn, combining zero-copy string/[]byte views with receiver container reuse.\n", name)
		b.WriteString("// Decoded strings and []byte fields alias b; do not mutate or reuse b while v is in use. Unused slice tails are zeroed and maps are cleared.")
	case m.zeroCopy:
		fmt.Fprintf(&b, "// %s decodes v in wire-v1 format from b starting at offset tn without copying strings or byte slices.\n", name)
		b.WriteString("// Decoded strings and []byte fields alias b; do not mutate or reuse b while v is in use.")
	case m.reuse:
		fmt.Fprintf(&b, "// %s decodes v in wire-v1 format from b starting at offset tn, reusing existing slice, map, and pointer capacity on v.\n", name)
		b.WriteString("// Unused slice tails are zeroed and existing maps are cleared before decoding.")
	default:
		fmt.Fprintf(&b, "// %s decodes v in wire-v1 format from b starting at offset tn, returning the new offset or 0 on error.", name)
	}
	if m.withDepth {
		b.WriteString("\n// Enforces recursion budget d and returns 0, bstd.ErrDecodeLimit if d is nil or exhausted.")
	}
	return b.String()
}

func wrapTarget(target string) string {
	if strings.HasPrefix(target, "*") {
		return "(" + target + ")"
	}
	return target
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
	supportedFields := g.GetSupportedFields(ts)

	// Size()
	g.printf("// Size returns the exact wire-v1 encoded byte length of v.\n")
	g.printf("func (v *%s) Size() (s int) {\n", name)
	fixedSum := 0
	var dynamicTargets []struct {
		typ    ast.Expr
		target string
	}
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			if sz, ok := g.fixedWireSize(field.Type, map[string]bool{name: true}); ok {
				fixedSum += sz
			} else {
				dynamicTargets = append(dynamicTargets, struct {
					typ    ast.Expr
					target string
				}{field.Type, "v." + fName.Name})
			}
		}
	}
	if fixedSum > 0 {
		g.printf("\ts += %d\n", fixedSum)
	}
	for _, dt := range dynamicTargets {
		g.emitSizeStmt(dt.typ, dt.target, "s", "\t")
	}
	g.printf("\treturn\n}\n\n")

	// Marshal()
	g.printf("// Marshal encodes v in wire-v1 format into b starting at offset tn and returns the new offset.\n")
	g.printf("func (v *%s) Marshal(tn int, b []byte) (n int) {\n\tn = tn\n", name)
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			g.emitMarshalStmt(field.Type, "v."+fName.Name, "\t", false)
		}
	}
	g.printf("\treturn n\n}\n\n")

	// AppendMarshal()
	g.printf("// AppendMarshal encodes v in wire-v1 format in a single pass, appending to b and returning the extended slice.\n")
	g.printf("func (v *%s) AppendMarshal(b []byte) []byte {\n", name)
	if minSz := g.minWireSize(ts.Type, map[string]bool{name: true}); minSz > 0 {
		g.printf("\tb = bstd.Grow(b, %d)\n", minSz)
	}
	for _, field := range supportedFields {
		if g.IsUnsupportedType(field.Type) {
			continue
		}
		for _, fName := range field.Names {
			g.emitMarshalStmt(field.Type, "v."+fName.Name, "\t", true)
		}
	}
	g.printf("\treturn b\n}\n\n")

	// All 8 Unmarshal variants.
	depthNeeded := g.typeMaxDepth(ts) > 128
	for _, mode := range allUnmarshalModes {
		methodName := mode.name()
		g.printf("%s\n", mode.docComment())
		if mode.withDepth {
			g.printf("func (v *%s) %s(tn int, b []byte, d *bstd.DecodeDepth) (n int, err error) {\n", name, methodName)
			g.printf("\tif d == nil {\n\t\treturn 0, bstd.ErrDecodeLimit\n\t}\n\tn = tn\n")
		} else {
			g.printf("func (v *%s) %s(tn int, b []byte) (n int, err error) {\n", name, methodName)
			if depthNeeded {
				g.printf("\tvar d bstd.DecodeDepth\n\tbstd.InitDecodeDepth(&d, bstd.MaxDecodeDepth)\n\treturn v.%s(tn, b, &d)\n}\n\n", mode.depthName())
				continue
			}
			g.printf("\tn = tn\n")
		}
		for _, field := range supportedFields {
			if g.IsUnsupportedType(field.Type) {
				continue
			}
			for _, fName := range field.Names {
				g.emitUnmarshalStmt(field.Type, "v."+fName.Name, mode, "\t", 0)
			}
		}
		g.printf("\treturn n, nil\n}\n\n")
	}
	return nil
}

func (g *emitter) generateGoMapAliasMethods(ts *ast.TypeSpec) error {
	name := ts.Name.Name
	mapType := ts.Type.(*ast.MapType)
	if g.IsUnsupportedType(mapType) {
		return nil
	}

	g.printf("// Size returns the exact wire-v1 encoded byte length of v.\n")
	g.printf("func (v *%s) Size() (s int) {\n", name)
	g.emitSizeStmt(mapType, "(*v)", "s", "\t")
	g.printf("\treturn\n}\n\n")

	g.printf("// Marshal encodes v in wire-v1 format into b starting at offset tn and returns the new offset.\n")
	g.printf("func (v *%s) Marshal(tn int, b []byte) (n int) {\n\tn = tn\n", name)
	g.emitMarshalStmt(mapType, "(*v)", "\t", false)
	g.printf("\treturn n\n}\n\n")

	g.printf("// AppendMarshal encodes v in wire-v1 format in a single pass, appending to b and returning the extended slice.\n")
	g.printf("func (v *%s) AppendMarshal(b []byte) []byte {\n", name)
	if minSz := g.minWireSize(mapType, map[string]bool{name: true}); minSz > 0 {
		g.printf("\tb = bstd.Grow(b, %d)\n", minSz)
	}
	g.emitMarshalStmt(mapType, "(*v)", "\t", true)
	g.printf("\treturn b\n}\n\n")

	depthNeeded := g.typeMaxDepth(ts) > 128
	for _, mode := range allUnmarshalModes {
		methodName := mode.name()
		g.printf("%s\n", mode.docComment())
		if mode.withDepth {
			g.printf("func (v *%s) %s(tn int, b []byte, d *bstd.DecodeDepth) (n int, err error) {\n", name, methodName)
			g.printf("\tif d == nil {\n\t\treturn 0, bstd.ErrDecodeLimit\n\t}\n\tn = tn\n")
		} else {
			g.printf("func (v *%s) %s(tn int, b []byte) (n int, err error) {\n", name, methodName)
			if depthNeeded {
				g.printf("\tvar d bstd.DecodeDepth\n\tbstd.InitDecodeDepth(&d, bstd.MaxDecodeDepth)\n\treturn v.%s(tn, b, &d)\n}\n\n", mode.depthName())
				continue
			}
			g.printf("\tn = tn\n")
		}
		g.emitUnmarshalStmt(mapType, "(*v)", mode, "\t", 0)
		g.printf("\treturn n, nil\n}\n\n")
	}
	return nil
}

func (g *emitter) fixedWireSize(expr ast.Expr, seen map[string]bool) (int, bool) {
	switch t := expr.(type) {
	case *ast.Ident:
		if ts, ok := g.TypeSpecs[t.Name]; ok {
			if seen[t.Name] {
				return 0, false
			}
			next := copySeen(seen, t.Name)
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

func (g *emitter) minWireSize(expr ast.Expr, seen map[string]bool) int {
	if sz, ok := g.fixedWireSize(expr, seen); ok {
		return sz
	}
	switch t := expr.(type) {
	case *ast.Ident:
		if ts, ok := g.TypeSpecs[t.Name]; ok {
			if seen[t.Name] {
				return 0
			}
			return g.minWireSize(ts.Type, copySeen(seen, t.Name))
		}
		return 1
	case *ast.SelectorExpr:
		return 1
	case *ast.StarExpr:
		return 1
	case *ast.ArrayType:
		if t.Len != nil {
			count, err := strconv.Atoi(g.ExprToString(t.Len))
			if err != nil {
				return 0
			}
			return count * g.minWireSize(t.Elt, seen)
		}
		if g.isGoByteExpr(t.Elt) {
			return 1
		}
		return 5
	case *ast.MapType:
		return 5
	case *ast.StructType:
		if t.Fields == nil {
			return 0
		}
		total := 0
		for _, f := range t.Fields.List {
			if g.ShouldIgnoreField(f) || g.IsUnsupportedType(f.Type) {
				continue
			}
			count := len(f.Names)
			if count == 0 {
				count = 1
			}
			total += count * g.minWireSize(f.Type, seen)
		}
		return total
	default:
		return 0
	}
}

func copySeen(seen map[string]bool, add string) map[string]bool {
	next := make(map[string]bool, len(seen)+1)
	for k := range seen {
		next[k] = true
	}
	next[add] = true
	return next
}

func (g *emitter) emitSizeStmt(expr ast.Expr, target, sumVar, indent string) {
	if sz, ok := g.fixedWireSize(expr, map[string]bool{}); ok {
		if sz > 0 {
			g.printf("%s%s += %d\n", indent, sumVar, sz)
		}
		return
	}
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		g.printf("%s%s += %s.Size()\n", indent, sumVar, target)
		return
	}
	switch t := expr.(type) {
	case *ast.Ident:
		info := g.getTypeInfo(t)
		sizer := "bstd.Size" + strings.Title(info.TypeName)
		if info.TypeName == "rune" {
			sizer = "bstd.SizeInt32"
		}
		if info.TypeName == "byte" {
			g.printf("%s%s += %s()\n", indent, sumVar, sizer)
		} else {
			g.printf("%s%s += %s(%s)\n", indent, sumVar, sizer, target)
		}
	case *ast.SelectorExpr:
		g.printf("%s%s += %s.Size()\n", indent, sumVar, target)
	case *ast.StarExpr:
		g.printf("%s%s += 1\n", indent, sumVar)
		g.printf("%sif %s != nil {\n", indent, target)
		g.emitSizeStmt(t.X, "(*"+target+")", sumVar, indent+"\t")
		g.printf("%s}\n", indent)
	case *ast.ArrayType:
		if t.Len != nil {
			if g.isGoByteExpr(t.Elt) {
				g.printf("%s%s += %s\n", indent, sumVar, g.ExprToString(t.Len))
				return
			}
			id := g.nextSeq()
			g.printf("%sfor i%d := range %s {\n", indent, id, target)
			g.emitSizeStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), sumVar, indent+"\t")
			g.printf("%s}\n", indent)
			return
		}
		if g.isGoByteExpr(t.Elt) {
			g.printf("%s%s += bstd.SizeBytes(%s)\n", indent, sumVar, target)
			return
		}
		if eltSz, ok := g.fixedWireSize(t.Elt, map[string]bool{}); ok {
			g.printf("%s%s += 4 + bstd.SizeUint(uint(len(%s))) + len(%s)*%d\n", indent, sumVar, target, target, eltSz)
			return
		}
		id := g.nextSeq()
		g.printf("%s%s += 4 + bstd.SizeUint(uint(len(%s)))\n", indent, sumVar, target)
		g.printf("%sfor i%d := range %s {\n", indent, id, target)
		g.emitSizeStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), sumVar, indent+"\t")
		g.printf("%s}\n", indent)
	case *ast.MapType:
		kSz, kFixed := g.fixedWireSize(t.Key, map[string]bool{})
		vSz, vFixed := g.fixedWireSize(t.Value, map[string]bool{})
		g.printf("%s%s += 4 + bstd.SizeUint(uint(len(%s)))\n", indent, sumVar, target)
		switch {
		case kFixed && vFixed:
			if kSz+vSz > 0 {
				g.printf("%s%s += len(%s) * %d\n", indent, sumVar, target, kSz+vSz)
			}
		case kFixed:
			if kSz > 0 {
				g.printf("%s%s += len(%s) * %d\n", indent, sumVar, target, kSz)
			}
			id := g.nextSeq()
			g.printf("%sfor _, val%d := range %s {\n", indent, id, target)
			g.emitSizeStmt(t.Value, fmt.Sprintf("val%d", id), sumVar, indent+"\t")
			g.printf("%s}\n", indent)
		case vFixed:
			if vSz > 0 {
				g.printf("%s%s += len(%s) * %d\n", indent, sumVar, target, vSz)
			}
			id := g.nextSeq()
			g.printf("%sfor k%d := range %s {\n", indent, id, target)
			g.emitSizeStmt(t.Key, fmt.Sprintf("k%d", id), sumVar, indent+"\t")
			g.printf("%s}\n", indent)
		default:
			id := g.nextSeq()
			g.printf("%sfor k%d, val%d := range %s {\n", indent, id, id, target)
			g.emitSizeStmt(t.Key, fmt.Sprintf("k%d", id), sumVar, indent+"\t")
			g.emitSizeStmt(t.Value, fmt.Sprintf("val%d", id), sumVar, indent+"\t")
			g.printf("%s}\n", indent)
		}
	}
}

func (g *emitter) emitMarshalStmt(expr ast.Expr, target, indent string, appendMode bool) {
	typeName := g.ExprToString(expr)
	if _, ok := g.TypeSpecs[typeName]; ok {
		if appendMode {
			g.printf("%sb = %s.AppendMarshal(b)\n", indent, target)
		} else {
			g.printf("%sn = %s.Marshal(n, b)\n", indent, target)
		}
		return
	}
	switch t := expr.(type) {
	case *ast.Ident:
		info := g.getTypeInfo(t)
		fn := info.Marshaler
		if appendMode {
			fn = strings.Replace(fn, "bstd.Marshal", "bstd.Append", 1)
			g.printf("%sb = %s(b, %s)\n", indent, fn, target)
		} else {
			g.printf("%sn = %s(n, b, %s)\n", indent, fn, target)
		}
	case *ast.SelectorExpr:
		if typeName == "time.Time" {
			if appendMode {
				g.printf("%sb = bstd.AppendTime(b, %s)\n", indent, target)
			} else {
				g.printf("%sn = bstd.MarshalTime(n, b, %s)\n", indent, target)
			}
			return
		}
		if appendMode {
			g.printf("%sb = %s.AppendMarshal(b)\n", indent, target)
		} else {
			g.printf("%sn = %s.Marshal(n, b)\n", indent, target)
		}
	case *ast.StarExpr:
		g.printf("%sif %s != nil {\n", indent, target)
		if appendMode {
			g.printf("%s\tb = bstd.AppendBool(b, true)\n", indent)
		} else {
			g.printf("%s\tn = bstd.MarshalBool(n, b, true)\n", indent)
		}
		g.emitMarshalStmt(t.X, "(*"+target+")", indent+"\t", appendMode)
		g.printf("%s} else {\n", indent)
		if appendMode {
			g.printf("%s\tb = bstd.AppendBool(b, false)\n", indent)
		} else {
			g.printf("%s\tn = bstd.MarshalBool(n, b, false)\n", indent)
		}
		g.printf("%s}\n", indent)
	case *ast.ArrayType:
		if t.Len != nil {
			if g.isGoByteExpr(t.Elt) {
				if appendMode {
					g.printf("%sb = bstd.AppendByteArray(b, %s[:])\n", indent, wrapTarget(target))
				} else {
					g.printf("%sn = bstd.MarshalByteArray(n, b, %s[:])\n", indent, wrapTarget(target))
				}
				return
			}
			id := g.nextSeq()
			g.printf("%sfor i%d := range %s {\n", indent, id, target)
			g.emitMarshalStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), indent+"\t", appendMode)
			g.printf("%s}\n", indent)
			return
		}
		if g.isGoByteExpr(t.Elt) {
			if appendMode {
				g.printf("%sb = bstd.AppendBytes(b, %s)\n", indent, target)
			} else {
				g.printf("%sn = bstd.MarshalBytes(n, b, %s)\n", indent, target)
			}
			return
		}
		id := g.nextSeq()
		if appendMode {
			g.printf("%sb = bstd.AppendUint(b, uint(len(%s)))\n", indent, target)
		} else {
			g.printf("%sn = bstd.MarshalUint(n, b, uint(len(%s)))\n", indent, target)
		}
		g.printf("%sfor i%d := range %s {\n", indent, id, target)
		g.emitMarshalStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), indent+"\t", appendMode)
		g.printf("%s}\n", indent)
		if appendMode {
			g.printf("%sb = bstd.AppendTerminator(b)\n", indent)
		} else {
			g.printf("%sn = bstd.MarshalTerminator(n, b)\n", indent)
		}
	case *ast.MapType:
		id := g.nextSeq()
		if appendMode {
			g.printf("%sb = bstd.AppendUint(b, uint(len(%s)))\n", indent, target)
		} else {
			g.printf("%sn = bstd.MarshalUint(n, b, uint(len(%s)))\n", indent, target)
		}
		g.printf("%sfor k%d, val%d := range %s {\n", indent, id, id, target)
		g.emitMarshalStmt(t.Key, fmt.Sprintf("k%d", id), indent+"\t", appendMode)
		g.emitMarshalStmt(t.Value, fmt.Sprintf("val%d", id), indent+"\t", appendMode)
		g.printf("%s}\n", indent)
		if appendMode {
			g.printf("%sb = bstd.AppendTerminator(b)\n", indent)
		} else {
			g.printf("%sn = bstd.MarshalTerminator(n, b)\n", indent)
		}
	}
}

func (g *emitter) emitErrReturn(indent, errExpr string, activeDepth int) {
	if activeDepth == 1 {
		g.printf("%s\td.Leave()\n", indent)
	} else if activeDepth > 1 {
		g.printf("%s\tfor range %d {\n%s\t\td.Leave()\n%s\t}\n", indent, activeDepth, indent, indent)
	}
	g.printf("%s\treturn 0, %s\n", indent, errExpr)
}

func (g *emitter) emitErrCheck(indent string, activeDepth int) {
	g.printf("%sif err != nil {\n", indent)
	g.emitErrReturn(indent, "err", activeDepth)
	g.printf("%s}\n", indent)
}

func (g *emitter) emitDepthEnter(indent string, mode unmarshalMode, activeDepth int) int {
	if !mode.withDepth {
		return activeDepth
	}
	g.printf("%sif err = d.Enter(); err != nil {\n", indent)
	g.emitErrReturn(indent, "err", activeDepth)
	g.printf("%s}\n", indent)
	return activeDepth + 1
}

func (g *emitter) emitUnmarshalStmt(expr ast.Expr, target string, mode unmarshalMode, indent string, activeDepth int) {
	typeName := g.ExprToString(expr)
	depthArg := ""
	if mode.withDepth {
		depthArg = ", d"
	}
	if _, ok := g.TypeSpecs[typeName]; ok {
		g.printf("%sn, err = %s.%s(n, b%s)\n", indent, target, mode.name(), depthArg)
		g.emitErrCheck(indent, activeDepth)
		return
	}
	switch t := expr.(type) {
	case *ast.Ident:
		info := g.getTypeInfo(t)
		fn := info.Unmarshaler
		if mode.zeroCopy && t.Name == "string" {
			fn = "bstd.UnmarshalUnsafeString"
		}
		g.printf("%sn, %s, err = %s(n, b)\n", indent, target, fn)
		g.emitErrCheck(indent, activeDepth)
	case *ast.SelectorExpr:
		if typeName == "time.Time" {
			g.printf("%sn, %s, err = bstd.UnmarshalTime(n, b)\n", indent, target)
		} else {
			g.printf("%sn, err = %s.%s(n, b%s)\n", indent, target, mode.name(), depthArg)
		}
		g.emitErrCheck(indent, activeDepth)
	case *ast.StarExpr:
		id := g.nextSeq()
		eltType := g.ExprToString(t.X)
		innerDepth := g.emitDepthEnter(indent, mode, activeDepth)
		g.printf("%svar has%d bool\n", indent, id)
		g.printf("%sn, has%d, err = bstd.UnmarshalBool(n, b)\n", indent, id)
		g.emitErrCheck(indent, innerDepth)
		g.printf("%sif !has%d {\n", indent, id)
		g.printf("%s\t%s = nil\n", indent, target)
		g.printf("%s} else {\n", indent)
		if mode.reuse {
			g.printf("%s\tif %s == nil {\n%s\t\t%s = new(%s)\n%s\t}\n", indent, target, indent, target, eltType, indent)
		} else {
			g.printf("%s\t%s = new(%s)\n", indent, target, eltType)
		}
		g.emitUnmarshalStmt(t.X, "(*"+target+")", mode, indent+"\t", innerDepth)
		g.printf("%s}\n", indent)
		if mode.withDepth {
			g.printf("%sd.Leave()\n", indent)
		}
	case *ast.ArrayType:
		if t.Len != nil {
			if g.isGoByteExpr(t.Elt) {
				g.printf("%sn, err = bstd.UnmarshalByteArray(n, b, %s[:])\n", indent, wrapTarget(target))
				g.emitErrCheck(indent, activeDepth)
				return
			}
			id := g.nextSeq()
			innerDepth := g.emitDepthEnter(indent, mode, activeDepth)
			g.printf("%sfor i%d := range %s {\n", indent, id, target)
			g.emitUnmarshalStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), mode, indent+"\t", innerDepth)
			g.printf("%s}\n", indent)
			if mode.withDepth {
				g.printf("%sd.Leave()\n", indent)
			}
			return
		}
		if g.isGoByteExpr(t.Elt) {
			switch {
			case mode.zeroCopy:
				g.printf("%sn, %s, err = bstd.UnmarshalBytesCropped(n, b)\n", indent, target)
			case mode.reuse:
				g.printf("%sn, err = bstd.UnmarshalBytesInto(n, b, &%s)\n", indent, wrapTarget(target))
			default:
				g.printf("%sn, %s, err = bstd.UnmarshalBytesCopied(n, b)\n", indent, target)
			}
			g.emitErrCheck(indent, activeDepth)
			return
		}
		id := g.nextSeq()
		eltType := g.ExprToString(t.Elt)
		innerDepth := g.emitDepthEnter(indent, mode, activeDepth)
		g.printf("%svar us%d uint\n", indent, id)
		g.printf("%sn, us%d, err = bstd.UnmarshalUint(n, b)\n", indent, id)
		g.emitErrCheck(indent, innerDepth)
		g.printf("%svar cnt%d int\n", indent, id)
		g.printf("%scnt%d, err = bstd.CheckSliceCount[%s](b, n, us%d)\n", indent, id, eltType, id)
		g.emitErrCheck(indent, innerDepth)
		g.printf("%sif cnt%d == 0 {\n", indent, id)
		if mode.reuse {
			g.printf("%s\tif len(%s) > 0 {\n%s\t\tclear(%s)\n%s\t\t%s = %s[:0]\n%s\t}\n", indent, target, indent, target, indent, target, wrapTarget(target), indent)
		} else {
			g.printf("%s\t%s = nil\n", indent, target)
		}
		g.printf("%s} else {\n", indent)
		if mode.reuse {
			g.printf("%s\tif cap(%s) >= cnt%d {\n", indent, target, id)
			g.printf("%s\t\tif len(%s) > cnt%d {\n%s\t\t\tclear(%s[cnt%d:len(%s)])\n%s\t\t}\n", indent, target, id, indent, wrapTarget(target), id, target, indent)
			g.printf("%s\t\t%s = %s[:cnt%d]\n", indent, target, wrapTarget(target), id)
			g.printf("%s\t} else {\n%s\t\t%s = make([]%s, cnt%d)\n%s\t}\n", indent, indent, target, eltType, id, indent)
		} else {
			g.printf("%s\t%s = make([]%s, cnt%d)\n", indent, target, eltType, id)
		}
		g.printf("%s\tfor i%d := 0; i%d < cnt%d; i%d++ {\n", indent, id, id, id, id)
		g.emitUnmarshalStmt(t.Elt, fmt.Sprintf("%s[i%d]", wrapTarget(target), id), mode, indent+"\t\t", innerDepth)
		g.printf("%s\t}\n", indent)
		g.printf("%s}\n", indent)
		g.printf("%sn, err = bstd.CheckTerminator(n, b)\n", indent)
		if mode.withDepth {
			g.printf("%sd.Leave()\n", indent)
		}
		g.emitErrCheck(indent, activeDepth)
	case *ast.MapType:
		id := g.nextSeq()
		keyType := g.ExprToString(t.Key)
		valType := g.ExprToString(t.Value)
		innerDepth := g.emitDepthEnter(indent, mode, activeDepth)
		g.printf("%svar us%d uint\n", indent, id)
		g.printf("%sn, us%d, err = bstd.UnmarshalUint(n, b)\n", indent, id)
		g.emitErrCheck(indent, innerDepth)
		g.printf("%svar cnt%d int\n", indent, id)
		g.printf("%scnt%d, err = bstd.CheckMapCount[%s, %s](b, n, us%d)\n", indent, id, keyType, valType, id)
		g.emitErrCheck(indent, innerDepth)
		g.printf("%sif cnt%d == 0 {\n", indent, id)
		if mode.reuse {
			g.printf("%s\tif %s != nil {\n%s\t\tclear(%s)\n%s\t}\n", indent, target, indent, target, indent)
		} else {
			g.printf("%s\t%s = nil\n", indent, target)
		}
		g.printf("%s} else {\n", indent)
		if mode.reuse {
			g.printf("%s\tif %s == nil {\n%s\t\t%s = make(map[%s]%s, cnt%d)\n%s\t} else {\n%s\t\tclear(%s)\n%s\t}\n", indent, target, indent, target, keyType, valType, id, indent, indent, target, indent)
		} else {
			g.printf("%s\t%s = make(map[%s]%s, cnt%d)\n", indent, target, keyType, valType, id)
		}
		g.printf("%s\tfor i%d := 0; i%d < cnt%d; i%d++ {\n", indent, id, id, id, id)
		g.printf("%s\t\tvar k%d %s\n", indent, id, keyType)
		g.emitUnmarshalStmt(t.Key, fmt.Sprintf("k%d", id), mode, indent+"\t\t", innerDepth)
		g.printf("%s\t\tvar val%d %s\n", indent, id, valType)
		g.emitUnmarshalStmt(t.Value, fmt.Sprintf("val%d", id), mode, indent+"\t\t", innerDepth)
		g.printf("%s\t\tif _, exists%d := %s[k%d]; exists%d {\n", indent, id, wrapTarget(target), id, id)
		g.emitErrReturn(indent+"\t\t", "bstd.ErrDuplicateKey", innerDepth)
		g.printf("%s\t\t}\n", indent)
		g.printf("%s\t\t%s[k%d] = val%d\n", indent, wrapTarget(target), id, id)
		g.printf("%s\t}\n", indent)
		g.printf("%s}\n", indent)
		g.printf("%sn, err = bstd.CheckTerminator(n, b)\n", indent)
		if mode.withDepth {
			g.printf("%sd.Leave()\n", indent)
		}
		g.emitErrCheck(indent, activeDepth)
	}
}

func (g *emitter) isGoByteExpr(expr ast.Expr) bool {
	return g.getTypeInfo(expr).TypeName == "byte"
}

func (g *emitter) typeMaxDepth(ts *ast.TypeSpec) int {
	return g.exprMaxDepth(ts.Type, map[string]bool{ts.Name.Name: true})
}

func (g *emitter) exprMaxDepth(expr ast.Expr, seen map[string]bool) int {
	switch t := expr.(type) {
	case *ast.Ident:
		if ts, ok := g.TypeSpecs[t.Name]; ok {
			if seen[t.Name] {
				return 129
			}
			return g.exprMaxDepth(ts.Type, copySeen(seen, t.Name))
		}
		return 0
	case *ast.StructType:
		if t.Fields == nil {
			return 0
		}
		maxD := 0
		for _, f := range t.Fields.List {
			if g.ShouldIgnoreField(f) || g.IsUnsupportedType(f.Type) {
				continue
			}
			if d := g.exprMaxDepth(f.Type, seen); d > maxD {
				maxD = d
			}
		}
		return maxD
	case *ast.StarExpr:
		return 1 + g.exprMaxDepth(t.X, seen)
	case *ast.ArrayType:
		if g.isGoByteExpr(t.Elt) {
			return 0
		}
		return 1 + g.exprMaxDepth(t.Elt, seen)
	case *ast.MapType:
		kd := g.exprMaxDepth(t.Key, seen)
		vd := g.exprMaxDepth(t.Value, seen)
		if vd > kd {
			kd = vd
		}
		return 1 + kd
	default:
		return 0
	}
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

	g.printf("func Benchmark%sAppendMarshal(b *testing.B) {\n", name)
	g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
	g.printf("\tbuf := make([]byte, 0, v.Size())\n\tb.ReportAllocs()\n\tb.ResetTimer()\n")
	g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tbuf = v.AppendMarshal(buf[:0])\n\t}\n}\n\n")

	for _, op := range []string{"Unmarshal", "UnmarshalZeroCopy", "UnmarshalReuse", "UnmarshalZeroCopyReuse"} {
		g.printf("func Benchmark%s%s(b *testing.B) {\n", name, op)
		g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
		g.printf("\tbuf := make([]byte, v.Size())\n\tv.Marshal(0, buf)\n\tvar out %s\n", name)
		g.printf("\tb.ReportAllocs()\n\tb.ResetTimer()\n")
		g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tn, err := out.%s(0, buf)\n\t\tif err != nil || n != len(buf) {\n\t\t\tb.Fatal(n, err)\n\t\t}\n\t}\n}\n\n", op)
	}

	g.printf("func Benchmark%sUnmarshalWithDepth(b *testing.B) {\n", name)
	g.printf("\tv := Generate%s(rand.New(rand.NewSource(1)), gen.MaxDepth)\n", name)
	g.printf("\tbuf := make([]byte, v.Size())\n\tv.Marshal(0, buf)\n\tdepth := bstd.NewDecodeDepth(bstd.MaxDecodeDepth)\n\tvar out %s\n", name)
	g.printf("\tb.ReportAllocs()\n\tb.ResetTimer()\n")
	g.printf("\tfor i := 0; i < b.N; i++ {\n\t\tn, err := out.UnmarshalWithDepth(0, buf, depth)\n\t\tif err != nil || n != len(buf) {\n\t\t\tb.Fatal(n, err)\n\t\t}\n\t}\n}\n\n")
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

type typeGenInfo struct {
	TypeName    string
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
		title := strings.Title(t.Name)
		if t.Name == "byte" || t.Name == "uint8" {
			title, typeName = "Byte", "byte"
		} else if t.Name == "rune" {
			title, typeName = "Int32", "rune"
		}
		return typeGenInfo{
			TypeName:    typeName,
			Marshaler:   "bstd.Marshal" + title,
			Unmarshaler: "bstd.Unmarshal" + title,
		}
	default:
		return typeGenInfo{TypeName: typeName}
	}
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
		return "gen.Generate" + strings.Title(name)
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
