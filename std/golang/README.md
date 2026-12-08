# benc std (Go)

`bstd` (`github.com/banditmoscow1337/benc/v2/std/golang`) is the Go reference runtime for **Benc wire v1**. It provides raw sizing, skipping, marshalling, single-pass append encoding, and unmarshalling primitives with strict wire-v1 validation, zero-boxing typed callbacks, reuse/zero-copy helpers, fixed-size arrays, and explicit recursive decode-depth budgets.

## Installation

```bash
go get github.com/banditmoscow1337/benc/v2/std/golang
```

## Supported Types

`bstd` provides `Skip`, `Size`, `Marshal`, `Append`, and `Unmarshal` functions for:

- **Primitives**: `bool`, `byte`, `int8`, `int16`, `int32`, `int64`, `uint16`, `uint32`, `uint64`, `float32`, `float64`
- **Varints (native word width)**: `int`, `uint`, `uintptr` (`SkipVarint`, `SkipUint`, `SkipUintptr`)
- **Strings & Bytes**: `string` (strict UTF-8), `MarshalUnsafeString`/`UnmarshalUnsafeString` (zero-copy via `unsafe.String`/`unsafe.Slice`), and `[]byte` (`UnmarshalBytesCopied`, 3-index `UnmarshalBytesCropped`, `UnmarshalBytesInto`)
- **Time**: `time.Time` (signed 64-bit little-endian Unix nanoseconds; out-of-range timestamps panic on marshal)
- **Fixed-size arrays**: `[N]T` (`SizeArray`, `MarshalArray`, `UnmarshalArray`, `UnmarshalArrayFn`, `UnmarshalArrayPtrFn`) and `[N]byte` (`SizeByteArray`, `MarshalByteArray`, `UnmarshalByteArray`, `AppendByteArray`)
- **Collections & Pointers**: `[]T` (`SizeSlice`, `SizeFixedSlice`, `MarshalSlice`, `UnmarshalSlice`, `UnmarshalSliceFn`, `UnmarshalSlicePtrFn`, `SkipSlice`), `map[K]V` (`SizeMap`, `SizeMapFn`, `MarshalMap`, `UnmarshalMap`, `UnmarshalMapFn`, `UnmarshalMapValPtrFn`, `UnmarshalMapKeyPtrFn`, `UnmarshalMapPtrFn`, `SkipMap`), and `*T` (`SizePointer`, `MarshalPointer`, `UnmarshalPointer`, `UnmarshalPointerFn`, `UnmarshalPointerPtrFn`, `SkipPointer`)

### One-Pass Append & Reuse Helpers

- **Append encoding (`append.go`)**: `Grow`, `AppendTerminator`, `AppendBool`, `AppendByte`, `AppendInt8`, `AppendInt16`, `AppendInt32`, `AppendInt64`, `AppendUint16`, `AppendUint32`, `AppendUint64`, `AppendFloat32`, `AppendFloat64`, `AppendInt`, `AppendUint`, `AppendUintptr`, `AppendTime`, `AppendString`, `AppendBytes`, and `AppendByteArray`. Pass a reused slice (`buf[:0]`) to encode in one pass without pre-sizing.
- **Inline codegen & container reuse**: `UnmarshalBytesInto` decodes into `*dst` reusing existing capacity; `CheckTerminator`, `MarshalTerminator`, `CheckSliceCount`, and `CheckMapCount` support direct inline container loops in generated code.

### Zero-Boxing Typed APIs

When calling collection helpers manually, prefer the strongly-typed `*Fn` / `*PtrFn` entrypoints (`SizeMapFn`, `UnmarshalSliceFn`, `UnmarshalSlicePtrFn`, `UnmarshalArrayFn`, `UnmarshalArrayPtrFn`, `UnmarshalMapFn`, `UnmarshalMapValPtrFn`, `UnmarshalMapKeyPtrFn`, `UnmarshalMapPtrFn`, `UnmarshalPointerFn`, `UnmarshalPointerPtrFn`) to avoid `interface{}` boxing and achieve 0 allocs/op on empty slices, empty maps, and nil pointers.

## Generated Go Methods

Every struct or map-alias type processed by `benc -lang=go` receives direct inline methods with no closure or interface boxing overhead:

- **Encoding**:
  - `Size() int`: returns exact wire-v1 byte length using constant folding for fixed-width fields/arrays and `O(1)` sizing for slices/maps of fixed-size elements.
  - `Marshal(tn int, b []byte) int`: encodes into pre-sized buffer `b` starting at offset `tn`.
  - `AppendMarshal(b []byte) []byte`: encodes in a single pass, growing capacity once with `bstd.Grow` and appending to `b` (pass `buf[:0]` to reuse capacity).
- **Decoding** (each available with or without `*bstd.DecodeDepth`):
  - `Unmarshal` / `UnmarshalWithDepth`: standard safe decode; copies strings and `[]byte` fields and allocates new containers.
  - `UnmarshalZeroCopy` / `UnmarshalZeroCopyWithDepth`: decodes `string` via `UnmarshalUnsafeString` and `[]byte` via 3-index `UnmarshalBytesCropped` without allocating string/byte payloads. **Lifetime warning**: decoded `string` and `[]byte` fields alias `b`; do not mutate or reuse `b` while the decoded struct is in use.
  - `UnmarshalReuse` / `UnmarshalReuseWithDepth`: reuses existing slice capacity, clears existing maps via `clear()`, zeroes unused slice tails, reuses non-nil pointers, and reuses `[]byte` capacity via `UnmarshalBytesInto`, while safely copying strings and `[]byte`.
  - `UnmarshalZeroCopyReuse` / `UnmarshalZeroCopyReuseWithDepth`: combines zero-copy `string`/`[]byte` views with receiver container/pointer reuse to minimize allocations (`0 allocs/op` once warmed when no maps contain nested non-`byte` slices).

## Strict Wire-v1 Validation & Limits

Every decoder enforces strict wire-v1 rules and returns cursor `0` on error:

- **Resource limits**: `MaxDecodeBytes` (`64 << 20`, 64 MiB per field/allocation), `MaxDecodeElements` (`1 << 20`, 1,048,576 elements per collection), and `MaxDecodeDepth` (`128` nested composite calls when using `DecodeDepth`).
- **Validation**: rejects booleans other than `0`/`1` (`ErrInvalidBool`), invalid UTF-8 strings on both marshal and unmarshal/skip (`ErrInvalidUTF8`), missing or corrupted `01 01 01 01` collection trailers (`ErrInvalidTerminator`), duplicate decoded map keys (`ErrDuplicateKey`), varint overflows (`ErrOverflow`), out-of-range offsets or truncated buffers (`ErrBufTooSmall`), excessive sizes/counts/depth (`ErrDecodeLimit`), and callbacks that fail to advance the cursor (`ErrVerifyUnmarshal`).
- **Transactional writes**: `MarshalString`, `MarshalUnsafeString`, `MarshalBytes`, and `MarshalByteArray` validate capacity before writing so short buffers do not leave partial output.

## Recursive Depth Budgets (`depth.go`)

For recursive or untrusted nested structures, use `*DecodeDepth` and pass it through the `*WithDepth` entrypoints (generated `*Unmarshal*` methods on types exceeding depth 128 delegate to `*WithDepth` automatically):

- Heap or stack initialization: `NewDecodeDepth(maxDepth int) *DecodeDepth` or zero-allocation stack initialization with `InitDecodeDepth(d *DecodeDepth, maxDepth int)` (recommended: `MaxDecodeDepth = 128`; panics if `maxDepth <= 0`).
- Depth tracking: `(*DecodeDepth).Enter() error` and `(*DecodeDepth).Leave()`.
- Helper entrypoints: `SkipSliceWithDepth`, `SkipMapWithDepth`, `SkipPointerWithDepth`, `UnmarshalSliceWithDepth`, `UnmarshalMapWithDepth`, `UnmarshalPointerWithDepth`, `UnmarshalArrayWithDepth`.

`DecodeDepth` is not safe to share across goroutines; errors release entered depth frames, and `InitDecodeDepth` resets an existing value for sequential reuse.

## Basic Example

```go
package main

import (
	"fmt"

	bstd "github.com/banditmoscow1337/benc/v2/std/golang"
)

func main() {
	var buf []byte
	buf = bstd.AppendString(buf[:0], "My string")

	_, decoded, err := bstd.UnmarshalString(0, buf)
	if err != nil {
		panic(err)
	}
	fmt.Println("Decoded:", decoded)
}
```

## Collections & Depth Example

```go
package main

import (
	"fmt"
	"reflect"

	bstd "github.com/banditmoscow1337/benc/v2/std/golang"
)

func main() {
	myslice := []string{"Str Element 1", "Str Element 2", "Str Element 3"}
	mymap := map[string]string{
		"Str Key 1": "Str Val 1",
		"Str Key 2": "Str Val 2",
	}

	s := bstd.SizeSlice(myslice, bstd.SizeString)
	s += bstd.SizeMapFn(mymap, bstd.SizeString, bstd.SizeString)

	buf := make([]byte, s)
	n := bstd.MarshalSlice(0, buf, myslice, bstd.MarshalString)
	_ = bstd.MarshalMap(n, buf, mymap, bstd.MarshalString, bstd.MarshalString)

	var depth bstd.DecodeDepth
	bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)
	n, deserSlice, err := bstd.UnmarshalSliceWithDepth(0, buf, &depth, func(off int, b []byte, _ *bstd.DecodeDepth) (int, string, error) {
		return bstd.UnmarshalString(off, b)
	})
	if err != nil {
		panic(err)
	}
	_, deserMap, err := bstd.UnmarshalMapFn(n, buf, bstd.UnmarshalString, bstd.UnmarshalString)
	if err != nil {
		panic(err)
	}
	if !reflect.DeepEqual(myslice, deserSlice) || !reflect.DeepEqual(mymap, deserMap) {
		panic("mismatch")
	}
	fmt.Println("OK:", deserSlice, deserMap)
}
```

For generated structs, reuse a pooled buffer with `wire = v.AppendMarshal(wire[:0])` and decode back with `bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)` + `out.UnmarshalZeroCopyReuseWithDepth(0, wire, &depth)` (ensuring `wire` outlives `out`).