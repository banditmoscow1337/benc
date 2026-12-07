package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/banditmoscow1337/astgen"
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

const version = "2.0.0"

func main() {
	langFlag := flag.String("lang", "go", "Comma separated target generators: go, js, ts, py, rs, java, kt, cs, swift, scala, c, cpp")
	ignoreUnsupportedFlag := flag.Bool("ignore-unsupported", false, "Skip unsupported struct fields instead of failing validation")
	listFlag := flag.Bool("list-languages", false, "List the implemented parsers and generators")
	versionFlag := flag.Bool("version", false, "Print generator and wire version")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("benc %s (wire v1)\n", version)
		return
	}
	if *listFlag {
		fmt.Println("Parsers: .go, .c, .h, .cpp, .hpp, .js, .ts, .py, .rs, .java, .kt, .cs, .swift, .scala\nGenerators: go, js, ts, py, rs, java, kt, cs, swift, scala, c, cpp\nRun go test ./... for Go AST checks and (cd conformance && go test ./...) for cross-language runtime and wire validation.")
		return
	}

	args := flag.Args()
	if len(args) != 1 {
		log.Fatal("Usage: benc -lang=go,js,ts,py,rs,java,kt,cs,swift,scala,c,cpp <input_file.go|.c|.h|.cpp|.hpp|.js|.ts|.py|.rs|.java|.kt|.cs|.swift|.scala>")
	}
	if _, err := os.Stat(args[0]); err != nil {
		log.Fatal(err)
	}

	opts := common.Options{
		IgnoreUnsupported: *ignoreUnsupportedFlag,
	}
	var generators []astgen.Generator
	for _, raw := range strings.Split(*langFlag, ",") {
		lang := strings.TrimSpace(raw)
		switch lang {
		case "go":
			generators = append(generators, golang.GeneratorWithOptions(opts))
		case "js":
			generators = append(generators, common.AdaptGeneratorWithOptions("js", opts, func(ctx *common.Context) common.Generator { return javascript.New(ctx) }))
		case "ts":
			generators = append(generators, common.AdaptGeneratorWithOptions("ts", opts, typescript.New))
		case "py":
			generators = append(generators, common.AdaptGeneratorWithOptions("py", opts, python.New))
		case "rs":
			generators = append(generators, common.AdaptGeneratorWithOptions("rs", opts, rust.New))
		case "java":
			generators = append(generators, common.AdaptGeneratorWithOptions("java", opts, java.New))
		case "kt":
			generators = append(generators, common.AdaptGeneratorWithOptions("kt", opts, kotlin.New))
		case "cs":
			generators = append(generators, common.AdaptGeneratorWithOptions("cs", opts, csharp.New))
		case "swift":
			generators = append(generators, common.AdaptGeneratorWithOptions("swift", opts, swift.New))
		case "scala":
			generators = append(generators, common.AdaptGeneratorWithOptions("scala", opts, scala.New))
		case "c":
			generators = append(generators, common.AdaptGeneratorWithOptions("c", opts, func(ctx *common.Context) common.Generator { return c.New(ctx) }))
		case "cpp":
			generators = append(generators, common.AdaptGeneratorWithOptions("cpp", opts, cpp.New))
		default:
			log.Fatalf("unknown generator %q (available: go, js, ts, py, rs, java, kt, cs, swift, scala, c, cpp)", lang)
		}
	}

	pipeline := astgen.Pipeline{
		Parsers: []astgen.Parser{
			astgen.GoParser{},
			common.AdaptParser([]string{".c", ".h"}, c.Parse),
			common.AdaptParser([]string{".cpp", ".hpp"}, cpp.Parse),
			common.AdaptParser([]string{".js"}, javascript.Parse),
			common.AdaptParser([]string{".ts"}, typescript.Parse),
			common.AdaptParser([]string{".py"}, python.Parse),
			common.AdaptParser([]string{".rs"}, rust.Parse),
			common.AdaptParser([]string{".java"}, java.Parse),
			common.AdaptParser([]string{".kt"}, kotlin.Parse),
			common.AdaptParser([]string{".cs"}, csharp.Parse),
			common.AdaptParser([]string{".swift"}, swift.Parse),
			common.AdaptParser([]string{".scala"}, scala.Parse),
		},
		Generators: generators,
		WithTests:  true,
	}

	if err := pipeline.Run(args[0]); err != nil {
		log.Fatal(err)
	}
}
