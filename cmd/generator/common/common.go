// Package common provides shared AST validation, field filtering, and adapter
// helpers for benc's language parsers and generators.
package common

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"
	"strconv"

	"github.com/banditmoscow1337/astgen"
)

var errRecursive = errors.New("recursive type")

// Options configures benc validation and code generation behavior.
type Options struct {
	// IgnoreUnsupported skips struct fields with unsupported types, embedded
	// declarations, or unexported names instead of failing validation.
	IgnoreUnsupported bool
	// AllowGoTypes allows Go-specific types that are not portable across all
	// cross-language targets (such as `float32`/`float64` map keys).
	AllowGoTypes bool
}

// Generator is the legacy benc generator interface retained for existing
// language packages and conformance tests. New generators should implement
// astgen.Generator (or goemit.GoSpec) directly.
type Generator interface {
	Generate() error
	Tests() error
}

// Context embeds astgen.Context and adds benc-specific validation, field
// filtering, and output bridging for all 12 benc language targets.
type Context struct {
	*astgen.Context
	Output            *astgen.Output
	IgnoreUnsupported bool
	AllowGoTypes      bool
}

// NewContext creates a new shared context backed by astgen.Context.
func NewContext(inputFile string) *Context {
	return &Context{
		Context: astgen.NewContext(inputFile),
	}
}

// WrapContext wraps an existing astgen.Context (and optional buffered Output)
// for benc generators and validators.
func WrapContext(ctx *astgen.Context, out *astgen.Output) *Context {
	return WrapContextWithOptions(ctx, out, Options{})
}

// WrapContextWithOptions wraps an existing astgen.Context (and optional buffered
// Output) with explicit benc Options.
func WrapContextWithOptions(ctx *astgen.Context, out *astgen.Output, opts Options) *Context {
	return &Context{
		Context:           ctx,
		Output:            out,
		IgnoreUnsupported: opts.IgnoreUnsupported,
		AllowGoTypes:      opts.AllowGoTypes,
	}
}

// AdaptParser adapts a legacy `func(*common.Context) error` parser into an astgen.Parser.
func AdaptParser(exts []string, fn func(*Context) error) astgen.Parser {
	return &adaptedParser{exts: exts, fn: fn}
}

type adaptedParser struct {
	exts []string
	fn   func(*Context) error
}

func (p *adaptedParser) Extensions() []string { return p.exts }
func (p *adaptedParser) Parse(ctx *astgen.Context) error {
	return p.fn(WrapContext(ctx, nil))
}

// AdaptGenerator adapts a legacy benc Generator factory into an astgen.Generator
// (which also implements astgen.TestGenerator).
func AdaptGenerator(name string, factory func(*Context) Generator) astgen.Generator {
	return AdaptGeneratorWithOptions(name, Options{}, factory)
}

// AdaptGeneratorWithOptions adapts a legacy benc Generator factory into an
// astgen.Generator configured with opts.
func AdaptGeneratorWithOptions(name string, opts Options, factory func(*Context) Generator) astgen.Generator {
	return &adaptedGenerator{name: name, opts: opts, factory: factory}
}

type adaptedGenerator struct {
	name    string
	opts    Options
	factory func(*Context) Generator
}

func (g *adaptedGenerator) Name() string { return g.name }

func (g *adaptedGenerator) Validate(ctx *astgen.Context) error {
	return WrapContextWithOptions(ctx, nil, g.opts).Validate()
}

func (g *adaptedGenerator) Generate(ctx *astgen.Context, out *astgen.Output) error {
	return g.factory(WrapContextWithOptions(ctx, out, g.opts)).Generate()
}

func (g *adaptedGenerator) GenerateTests(ctx *astgen.Context, out *astgen.Output) error {
	return g.factory(WrapContextWithOptions(ctx, out, g.opts)).Tests()
}

// ShouldIgnoreField checks if the field is excluded via `benc:"-"` / `benc:"ignore"`
// struct tags or a `//benc:ignore` comment.
func (c *Context) ShouldIgnoreField(field *ast.Field) bool {
	return astgen.FieldTag(field, "benc").Ignored()
}

// IsUnsupportedType is retained for generated test helpers. Validation, rather than
// filtering, is responsible for rejecting every non-ignored unsupported field.
func (c *Context) IsUnsupportedType(expr ast.Expr) bool {
	return c.validateExpr(expr, nil, false) != nil
}

// GetSupportedFields filters fields of a struct based on benc ignore tags/comments
// and, when IgnoreUnsupported is enabled, omits embedded, unexported, or
// unsupported-type fields.
func (c *Context) GetSupportedFields(ts *ast.TypeSpec) []*ast.Field {
	var supportedFields []*ast.Field
	st, ok := ts.Type.(*ast.StructType)
	if !ok || st.Fields == nil {
		return nil
	}
	seen := map[string]bool{}
	if ts.Name != nil && ts.Name.Name != "" {
		seen[ts.Name.Name] = true
	}
	for _, field := range st.Fields.List {
		if c.ShouldIgnoreField(field) {
			continue
		}
		if c.IgnoreUnsupported {
			if len(field.Names) == 0 {
				continue
			}
			if c.validateExpr(field.Type, seen, false) != nil {
				continue
			}
			var exported []*ast.Ident
			for _, name := range field.Names {
				if token.IsIdentifier(name.Name) && name.IsExported() {
					exported = append(exported, name)
				}
			}
			if len(exported) == 0 {
				continue
			}
			if len(exported) != len(field.Names) {
				cloned := *field
				cloned.Names = exported
				supportedFields = append(supportedFields, &cloned)
				continue
			}
		}
		supportedFields = append(supportedFields, field)
	}
	return supportedFields
}

// WriteFile emits `<BaseName>_<prefix>.<lang>` into ctx.Output when running inside
// an astgen.Pipeline, or writes directly to ctx.OutputDir when invoked standalone.
func (ctx *Context) WriteFile(content *bytes.Buffer, prefix, lang string) error {
	name := astgen.DefaultFilename(ctx.BaseName, prefix, lang)
	if ctx.Output != nil {
		if err := ctx.Output.Emit(name, content.Bytes()); err != nil {
			return err
		}
		content.Reset()
		return nil
	}
	path := filepath.Join(ctx.OutputDir, name)
	if err := os.WriteFile(path, content.Bytes(), 0644); err != nil {
		return err
	}
	content.Reset()
	return nil
}

var bencTagSchema = &astgen.TagSchema{
	Namespace:        "benc",
	StrictDirectives: true,
	StrictFlags:      true,
	StrictOptions:    true,
	Flags: map[string]astgen.FlagRule{
		"-":      {Exclusive: true},
		"ignore": {Exclusive: true},
	},
}

// Validate checks the Go AST against benc wire v1 rules before creating any output.
func (c *Context) Validate() error {
	if len(c.Types) == 0 {
		return fmt.Errorf("%s: no supported declarations", c.InputFile)
	}
	c.TypeSpecs = make(map[string]*ast.TypeSpec, len(c.Types))
	for _, ts := range c.Types {
		if !token.IsIdentifier(ts.Name.Name) || !ts.Name.IsExported() {
			return c.Problem(ts.Pos(), "type %s must be exported", ts.Name.Name)
		}
		if _, exists := c.TypeSpecs[ts.Name.Name]; exists {
			return c.Problem(ts.Pos(), "duplicate type %s", ts.Name.Name)
		}
		c.TypeSpecs[ts.Name.Name] = ts
	}
	if err := bencTagSchema.Validate(c.Context); err != nil {
		return err
	}
	for _, ts := range c.Types {
		if ts.Assign.IsValid() {
			return c.Problem(ts.Pos(), "%s: type aliases are not supported; use a defined type", ts.Name.Name)
		}
		switch t := ts.Type.(type) {
		case *ast.StructType:
			if t.Fields == nil || len(t.Fields.List) == 0 {
				return c.Problem(ts.Pos(), "%s: empty structs are not supported", ts.Name.Name)
			}
			seen := map[string]bool{}
			included := 0
			for _, f := range t.Fields.List {
				if c.ShouldIgnoreField(f) {
					continue
				}
				if len(f.Names) == 0 {
					if c.IgnoreUnsupported {
						continue
					}
					return c.Problem(f.Pos(), "%s: embedded fields require benc:\"-\" or //benc:ignore", ts.Name.Name)
				}
				typeErr := c.validateExpr(f.Type, map[string]bool{ts.Name.Name: true}, false)
				for _, name := range f.Names {
					if seen[name.Name] {
						return c.Problem(name.Pos(), "%s.%s: duplicate field", ts.Name.Name, name.Name)
					}
					seen[name.Name] = true
					if !token.IsIdentifier(name.Name) || !name.IsExported() {
						if c.IgnoreUnsupported {
							continue
						}
						return c.Problem(name.Pos(), "%s.%s: field must be exported", ts.Name.Name, name.Name)
					}
					if typeErr != nil {
						if c.IgnoreUnsupported {
							continue
						}
						return c.Problem(f.Pos(), "%s.%s: %v", ts.Name.Name, name.Name, typeErr)
					}
					included++
				}
			}
			if included == 0 {
				return c.Problem(ts.Pos(), "%s: all fields are excluded", ts.Name.Name)
			}
		case *ast.MapType:
			if err := c.validateExpr(t, map[string]bool{ts.Name.Name: true}, false); err != nil {
				return c.Problem(ts.Pos(), "%s: %v", ts.Name.Name, err)
			}
		default:
			return c.Problem(ts.Pos(), "%s: only structs and named maps are supported", ts.Name.Name)
		}
	}
	return nil
}

var primitives = map[string]bool{
	"bool": true, "byte": true, "rune": true, "string": true,
	"int": true, "uint": true, "uintptr": true,
	"int8": true, "uint8": true, "int16": true, "uint16": true,
	"int32": true, "uint32": true, "int64": true, "uint64": true,
	"float32": true, "float64": true,
}

func (c *Context) validateExpr(e ast.Expr, seen map[string]bool, mapKey bool) error {
	switch t := e.(type) {
	case *ast.Ident:
		if primitives[t.Name] {
			if mapKey && (t.Name == "float32" || t.Name == "float64") && !c.AllowGoTypes {
				return fmt.Errorf("floating map keys are not supported across all targets")
			}
			return nil
		}
		if mapKey {
			return fmt.Errorf("named map keys are not supported across all targets")
		}
		ts, ok := c.TypeSpecs[t.Name]
		if !ok {
			return fmt.Errorf("unknown or unsupported type %s", t.Name)
		}
		if seen[t.Name] {
			return fmt.Errorf("%w %s is not supported across all targets", errRecursive, t.Name)
		}
		if seen == nil {
			seen = map[string]bool{}
		}
		next := make(map[string]bool, len(seen)+1)
		for n := range seen {
			next[n] = true
		}
		next[t.Name] = true
		switch d := ts.Type.(type) {
		case *ast.MapType:
			return c.validateExpr(d, next, false)
		case *ast.StructType:
			if d.Fields == nil || len(d.Fields.List) == 0 {
				return fmt.Errorf("empty struct %s is not supported", t.Name)
			}
			included := 0
			for _, f := range d.Fields.List {
				if c.ShouldIgnoreField(f) {
					continue
				}
				if len(f.Names) == 0 {
					if c.IgnoreUnsupported {
						continue
					}
					return fmt.Errorf("embedded fields in %s require benc:\"-\" or //benc:ignore", t.Name)
				}
				if err := c.validateExpr(f.Type, next, false); err != nil {
					if c.IgnoreUnsupported && !errors.Is(err, errRecursive) {
						continue
					}
					return err
				}
				for _, name := range f.Names {
					if token.IsIdentifier(name.Name) && name.IsExported() {
						included++
					}
				}
			}
			if c.IgnoreUnsupported && included == 0 {
				return fmt.Errorf("all fields of %s are unsupported or excluded", t.Name)
			}
			return nil
		}
		return fmt.Errorf("unsupported named type %s", t.Name)
	case *ast.SelectorExpr:
		if mapKey {
			return fmt.Errorf("time map keys are not supported across all targets")
		}
		if c.ExprToString(t) == "time.Time" {
			return nil
		}
		return fmt.Errorf("unsupported imported type %s", c.ExprToString(t))
	case *ast.StarExpr:
		if mapKey {
			return fmt.Errorf("pointer map keys are not supported")
		}
		return c.validateExpr(t.X, seen, false)
	case *ast.ArrayType:
		if mapKey {
			return fmt.Errorf("collection map keys are not supported")
		}
		if t.Len != nil {
			lit, ok := t.Len.(*ast.BasicLit)
			if !ok || lit.Kind != token.INT {
				return fmt.Errorf("array length must be an integer literal")
			}
			n, err := strconv.ParseUint(lit.Value, 0, 31)
			if err != nil || n == 0 {
				return fmt.Errorf("array length must be a positive integer literal")
			}
		}
		return c.validateExpr(t.Elt, seen, false)
	case *ast.MapType:
		if mapKey {
			return fmt.Errorf("map key cannot be a map")
		}
		if err := c.validateExpr(t.Key, seen, true); err != nil {
			return err
		}
		return c.validateExpr(t.Value, seen, false)
	default:
		return fmt.Errorf("unsupported type %s", c.ExprToString(e))
	}
}
