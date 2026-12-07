# Contributing to Benc

Changes to a parser must preserve the supported Go AST field types and order;
changes to a generator must work with that same AST. Do not add a second
schema or silently omit unsupported source fields. When the wire changes,
first update `spec/wire-v1.md` and the independent corpus.

Before sending a PR, run `go test ./...` at the repository root and the
relevant checks in the unified `conformance/` Go module (for example
`cd conformance && go test -v -run TestRuntimes/<lang> ./...`,
`TestGeneratedWire/go/<lang>`, or `TestReleaseMetadata` if packaging changed).
CI runs the full `conformance/` suite with `-strict` across native compilers,
sanitizers, and package installation checks. See `spec/compatibility.md` for
the release gates and supported architectures.

Bug fixes, new ports and performance work are welcome. Include a regression
case for observable wire or AST behavior, and benchmarks for performance
changes.
