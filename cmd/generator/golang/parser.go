package golang

import (
	"github.com/banditmoscow1337/astgen"
	"github.com/banditmoscow1337/benc/v2/cmd/generator/common"
)

// Parse parses a Go source file into ctx using astgen.GoParser.
func Parse(ctx *common.Context) error {
	return (astgen.GoParser{}).Parse(ctx.Context)
}
