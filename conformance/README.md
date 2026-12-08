# Benc Conformance Suite

Unified Go test module replacing the former Python and Bash conformance scripts
(`check-release.py`, `runtime-tests.sh`, `generated-native.sh`,
`native-packages.sh`, `native-sanitizers.sh`, `package-smoke.sh`, and
`examples/quickstart.sh`).

All checks run via standard `go test` from this directory:

```sh
cd conformance

# Run everything supported by locally installed toolchains
go test -v ./...

# Fail instead of skipping when any required compiler/runtime is missing (CI mode)
go test -v -strict ./...

# Release version and LICENSE consistency across all manifests
go test -v -run TestReleaseMetadata ./...

# Pure-Go AST parity and deterministic generation across all 12 parsers
go test -v -run TestSourceASTParity ./...

# Runtime unit tests and package builds (go, c, cpp, python, javascript, java, rust, kotlin, csharp, swift, scala)
go test -v -run TestRuntimes/rust ./...

# Clean package installation smoke tests (python, javascript)
go test -v -run TestPackageSmoke ./...

# C and C++ ASan/UBSan checks
go test -v -run TestSanitizers ./...

# Cross-language producer -> consumer roundtrip verification
go test -v -run TestCrossDecode ./...

# Generated code hardening checks (depth limits, malformed frames, mode transitions)
go test -v -run TestGeneratedHardening ./...

# Go/C/C++ allocation & benchmark budget checks
go test -v -run TestAllocBudgets ./...

# Cross-language 12x12 matrix (source -> Go AST -> target wire check)
go test -v -run TestGeneratedWire/go/ ./...        # Go source -> all 12 targets
go test -v -run TestGeneratedWire/py/rs ./...      # Python source -> Rust target
go test -v -run TestGeneratedWire/.*/swift ./...   # All 12 sources -> Swift target
```
