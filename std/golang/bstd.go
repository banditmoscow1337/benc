// Package bstd implements the Go reference runtime for Benc wire v1.
//
// It provides strict wire-v1 sizing, skipping, marshalling, single-pass
// append encoding (Append*), and unmarshalling primitives, zero-boxing typed
// collection callbacks (*Fn / *PtrFn), zero-copy / buffer-reuse decoders,
// fixed-size array helpers, and per-operation recursion budgets (DecodeDepth).
//
// All decoders enforce resource bounds (MaxDecodeBytes, MaxDecodeElements, and
// DecodeDepth when passed), validate booleans, UTF-8 strings, collection
// terminators (01 01 01 01), and duplicate map keys, and return offset 0
// alongside a non-nil error if decoding fails.
package bstd

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"
	"strconv"
	"time"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/exp/constraints"
)

// Decoder, encoder, and validation errors returned or panicked by bstd.
var (
	// ErrBufTooSmall is returned when unmarshalling or skipping hits the end of the input slice,
	// or panicked when marshalling into an undersized destination buffer.
	ErrBufTooSmall = errors.New("buffer too small")
	// ErrReuseBufTooSmall is returned or panicked when a caller-supplied reuse buffer lacks capacity.
	ErrReuseBufTooSmall = errors.New("reuse buffer too small")
	// ErrOverflow is returned when a varint exceeds the host native integer width (32 or 64 bits).
	ErrOverflow = errors.New("varint overflows the native integer width")
	// ErrVerifyUnmarshal is returned when a callback fails to advance the read cursor cleanly.
	ErrVerifyUnmarshal = errors.New("check for a mistake in the unmarshal process")
	// ErrVerifyMarshal indicates a mismatch between calculated size and marshalled byte length.
	ErrVerifyMarshal = errors.New("check for a mistake in calculating the size or in the marshal process")
	// ErrDecodeLimit is returned when a decoded length/count exceeds MaxDecodeBytes or
	// MaxDecodeElements, or when DecodeDepth is nil or exhausted.
	ErrDecodeLimit = errors.New("decode resource limit exceeded")
	// ErrInvalidTerminator is returned when a slice or map lacks the 4-byte 01 01 01 01 trailer.
	ErrInvalidTerminator = errors.New("invalid collection terminator")
	// ErrInvalidBool is returned when a wire-v1 boolean byte is not 0x00 or 0x01.
	ErrInvalidBool = errors.New("invalid boolean byte")
	// ErrInvalidUTF8 is returned when decoding or skipping invalid UTF-8 strings, or panicked
	// when encoding invalid UTF-8 strings.
	ErrInvalidUTF8 = errors.New("invalid UTF-8 string")
	// ErrDuplicateKey is returned when decoding a map containing duplicate keys.
	ErrDuplicateKey = errors.New("duplicate map key")
)

const (
	// MaxDecodeBytes limits each decoded string, byte slice, or preallocated container memory budget
	// to 64 MiB.
	MaxDecodeBytes = 64 << 20
	// MaxDecodeElements limits each decoded slice or map to 1,048,576 elements.
	MaxDecodeElements = 1 << 20
)

func hasBytes(b []byte, n, size int) bool {
	return n >= 0 && n <= len(b) && size >= 0 && size <= len(b)-n
}

func payloadLength(b []byte, n int, length uint) (int, error) {
	if length > MaxDecodeBytes || length > uint(^uint(0)>>1) {
		return 0, ErrDecodeLimit
	}
	if !hasBytes(b, n, int(length)) {
		return 0, ErrBufTooSmall
	}
	return int(length), nil
}

func collectionCount(b []byte, n int, count uint, minimumPerElement, elementBytes uintptr) (int, error) {
	if count > MaxDecodeElements || count > uint(^uint(0)>>1) ||
		(elementBytes != 0 && count > uint(MaxDecodeBytes/elementBytes)) {
		return 0, ErrDecodeLimit
	}
	if !hasBytes(b, n, 4) {
		return 0, ErrBufTooSmall
	}
	if count > uint((len(b)-n-4)/int(minimumPerElement)) {
		return 0, ErrBufTooSmall
	}
	return int(count), nil
}

func checkTerminator(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 4) {
		return 0, ErrBufTooSmall
	}
	if binary.LittleEndian.Uint32(b[n:n+4]) != 0x01010101 {
		return 0, ErrInvalidTerminator
	}
	return n + 4, nil
}

// CheckTerminator verifies and consumes the 4-byte collection terminator (01 01 01 01) at n.
// Returns 0 and ErrBufTooSmall or ErrInvalidTerminator on failure.
func CheckTerminator(n int, b []byte) (int, error) {
	return checkTerminator(n, b)
}

// MarshalTerminator writes the 4-byte collection terminator (01 01 01 01) at n and returns n+4.
func MarshalTerminator(n int, b []byte) int {
	binary.LittleEndian.PutUint32(b[n:n+4], 0x01010101)
	return n + 4
}

// CheckSliceCount validates a decoded slice count against buffer bounds, MaxDecodeElements,
// and MaxDecodeBytes for element type T. Returns 0 on error.
func CheckSliceCount[T any](b []byte, n int, count uint) (int, error) {
	var t T
	return collectionCount(b, n, count, 1, unsafe.Sizeof(t))
}

// CheckMapCount validates a decoded map entry count against buffer bounds, MaxDecodeElements,
// and MaxDecodeBytes for key type K and value type V. Returns 0 on error.
func CheckMapCount[K comparable, V any](b []byte, n int, count uint) (int, error) {
	var k K
	var v V
	return collectionCount(b, n, count, 2, unsafe.Sizeof(k)+unsafe.Sizeof(v)+16)
}

func validProgress(before, after int, b []byte) bool {
	return after > before && hasBytes(b, after, 0)
}

// SizeFunc returns the wire-v1 encoded byte length of a value of type T.
type SizeFunc[T any] func(t T) int

// MarshalFunc encodes t into b starting at offset n and returns the new offset.
type MarshalFunc[T any] func(n int, b []byte, t T) int

// SkipString validates UTF-8 and skips over a length-prefixed wire-v1 string starting at n.
// Returns 0 and ErrOverflow, ErrDecodeLimit, ErrBufTooSmall, or ErrInvalidUTF8 on error.
func SkipString(n int, b []byte) (int, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, err
	}
	if !utf8.Valid(b[n : n+s]) {
		return 0, ErrInvalidUTF8
	}
	return n + s, nil
}

// SizeString returns the wire-v1 byte length needed to marshal str.
func SizeString(str string) int {
	v := len(str)
	return v + SizeUint(uint(v))
}

// MarshalString validates UTF-8 and encodes str at offset n in b, returning the new offset.
// Panics with ErrInvalidUTF8 if str is not valid UTF-8, or ErrBufTooSmall if b is too small.
func MarshalString(n int, b []byte, str string) int {
	if !utf8.ValidString(str) {
		panic(ErrInvalidUTF8)
	}
	l := len(str)
	if !hasBytes(b, n, SizeUint(uint(l))+l) {
		panic(ErrBufTooSmall)
	}
	n = MarshalUint(n, b, uint(l))
	return n + copy(b[n:], str)
}

// UnmarshalString decodes and validates a UTF-8 string starting at offset n in b,
// returning a freshly allocated string or cursor 0 on error (ErrOverflow,
// ErrDecodeLimit, ErrBufTooSmall, or ErrInvalidUTF8).
func UnmarshalString(n int, b []byte) (int, string, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, "", err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, "", err
	}
	if s == 0 {
		return n, "", nil
	}
	if !utf8.Valid(b[n : n+s]) {
		return 0, "", ErrInvalidUTF8
	}
	return n + s, string(b[n : n+s]), nil
}

// Deprecated: StringHeader is retained only for backwards compatibility; use
// unsafe.StringData and unsafe.String directly.
type StringHeader struct {
	Data *byte
	Len  int
}

// b2s converts byte slice to a string without memory allocation.
//
// Previously used: -- return *(*string)(unsafe.Pointer(&b))
//
// Removed because reflect.SliceHeader is deprecated, so I use unsafe.String
// see https://github.com/golang/go/issues/53003
func b2s(b []byte) string {
	return unsafe.String(&b[0], len(b))
}

// s2b converts string to a byte slice without memory allocation.
//
// Previously used: -- *(*[]byte)(unsafe.Pointer(&s))
//
// Removed because of: https://github.com/golang/go/issues/53003
// +
// because reflect.StringHeader is deprecated, so I use a new StringHeader type
// see https://github.com/golang/go/issues/53003#issuecomment-1145241692
func s2b(s string) []byte {
	return unsafe.Slice(unsafe.StringData(s), len(s))
}

// MarshalUnsafeString validates UTF-8 and encodes str at offset n in b using unsafe.Slice
// to read str without allocating. Panics with ErrInvalidUTF8 or ErrBufTooSmall on failure.
func MarshalUnsafeString(n int, b []byte, str string) int {
	if !utf8.ValidString(str) {
		panic(ErrInvalidUTF8)
	}
	l := len(str)
	if !hasBytes(b, n, SizeUint(uint(l))+l) {
		panic(ErrBufTooSmall)
	}
	n = MarshalUint(n, b, uint(l))
	return n + copy(b[n:], s2b(str))
}

// UnmarshalUnsafeString decodes and validates a UTF-8 string starting at offset n in b
// without copying or allocating. The returned string aliases b's backing array; callers
// must not mutate or reuse b while the string remains in use.
// Returns 0 and ErrOverflow, ErrDecodeLimit, ErrBufTooSmall, or ErrInvalidUTF8 on error.
func UnmarshalUnsafeString(n int, b []byte) (int, string, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, "", err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, "", err
	}
	if s == 0 {
		return n, "", nil
	}
	if !utf8.Valid(b[n : n+s]) {
		return 0, "", ErrInvalidUTF8
	}
	return n + s, b2s(b[n : n+s]), nil
}

// SkipSlice skips a length-prefixed wire-v1 slice using skipElement and verifies the
// 4-byte collection terminator. Panics if skipElement is nil; returns 0 on error.
func SkipSlice(n int, b []byte, skipElement func(n int, b []byte) (int, error)) (int, error) {
	if skipElement == nil {
		panic("benc: nil slice skipper")
	}
	// 1. Unmarshal the number of elements in the slice.
	n, elementCount, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, err
	}
	if _, err = collectionCount(b, n, elementCount, 1, 0); err != nil {
		return 0, err
	}

	// 2. Loop 'elementCount' times, calling the provided skipper for each element.
	for i := uint(0); i < elementCount; i++ {
		prev := n
		n, err = skipElement(n, b)
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
	}

	// 3. Finally, skip the 4-byte terminator.
	return checkTerminator(n, b)
}

// SizeSlice returns the wire-v1 byte length of slice with dynamic element sizes.
func SizeSlice[T any](slice []T, sizer SizeFunc[T]) (s int) {
	v := len(slice)
	s += 4 + SizeUint(uint(v))

	for _, t := range slice {
		s += sizer(t)
	}

	return
}

// SizeFixedSlice returns the wire-v1 byte length of slice when every element has fixed size elemSize.
func SizeFixedSlice[T any](slice []T, elemSize int) (s int) {
	v := len(slice)
	s += 4 + SizeUint(uint(v)) + v*elemSize
	return
}

// MarshalSlice encodes slice in wire-v1 format (length prefix, elements, and terminator) at offset n in b.
// Panics if b is too small.
func MarshalSlice[T any](n int, b []byte, slice []T, marshaler MarshalFunc[T]) int {
	n = MarshalUint(n, b, uint(len(slice)))
	for _, t := range slice {
		n = marshaler(n, b, t)
	}

	u := b[n : n+4]
	_ = u[3]
	u[0] = byte(1)
	u[1] = byte(1)
	u[2] = byte(1)
	u[3] = byte(1)
	return n + 4
}

// UnmarshalSliceFn decodes a slice using a strongly-typed value unmarshaler
// (no interface{} boxing; 0 allocs/op for empty slices). Returns 0 on error
// (ErrOverflow, ErrDecodeLimit, ErrBufTooSmall, ErrVerifyUnmarshal, or ErrInvalidTerminator).
func UnmarshalSliceFn[T any](n int, b []byte, fn func(int, []byte) (int, T, error)) (int, []T, error) {
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalSliceFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	var t T
	s, err := collectionCount(b, n, us, 1, unsafe.Sizeof(t))
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make([]T, s)
	for i := 0; i < s; i++ {
		prev := n
		n, t, err = fn(n, b)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(prev, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		ts[i] = t
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalSlicePtrFn unmarshals a slice using a strongly-typed pointer unmarshaler
// (no interface{} boxing; 0 allocs/op for empty slices).
func UnmarshalSlicePtrFn[T any](n int, b []byte, fn func(int, []byte, *T) (int, error)) (int, []T, error) {
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalSlicePtrFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	var t T
	s, err := collectionCount(b, n, us, 1, unsafe.Sizeof(t))
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make([]T, s)
	for i := 0; i < s; i++ {
		prev := n
		n, err = fn(n, b, &ts[i])
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(prev, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalSlice decodes a wire-v1 slice using either a value unmarshaler
// func(int, []byte) (int, T, error) or pointer unmarshaler func(int, []byte, *T) (int, error).
// Prefer UnmarshalSliceFn or UnmarshalSlicePtrFn on hot paths to avoid interface{} boxing.
func UnmarshalSlice[T any](n int, b []byte, unmarshaler interface{}) (int, []T, error) {
	switch p := unmarshaler.(type) {
	case func(n int, b []byte) (int, T, error):
		return UnmarshalSliceFn[T](n, b, p)
	case func(n int, b []byte, v *T) (int, error):
		return UnmarshalSlicePtrFn[T](n, b, p)
	default:
		panic("benc: invalid `unmarshaler` provided in `UnmarshalSlice`")
	}
}

// SizeArray returns the wire-v1 byte length of fixed-size array elements passed as slice s.
func SizeArray[T any](s []T, sizer SizeFunc[T]) (sz int) {
	for _, t := range s {
		sz += sizer(t)
	}
	return
}

// MarshalArray encodes fixed-size array elements s starting at offset n in b.
func MarshalArray[T any](n int, b []byte, s []T, marshaler MarshalFunc[T]) int {
	for _, t := range s {
		n = marshaler(n, b, t)
	}
	return n
}

// UnmarshalArrayFn unmarshals a fixed-size array into s without interface{} boxing.
func UnmarshalArrayFn[T any](n int, b []byte, s []T, fn func(int, []byte) (int, T, error)) (int, error) {
	if !hasBytes(b, n, 0) {
		return 0, ErrBufTooSmall
	}
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalArrayFn`")
	}
	var err error
	for i := range s {
		prev := n
		n, s[i], err = fn(n, b)
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
	}
	return n, nil
}

// UnmarshalArrayPtrFn unmarshals a fixed-size array into s using a pointer unmarshaler without interface{} boxing.
func UnmarshalArrayPtrFn[T any](n int, b []byte, s []T, fn func(int, []byte, *T) (int, error)) (int, error) {
	if !hasBytes(b, n, 0) {
		return 0, ErrBufTooSmall
	}
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalArrayPtrFn`")
	}
	var err error
	for i := range s {
		prev := n
		n, err = fn(n, b, &s[i])
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
	}
	return n, nil
}

// UnmarshalArray decodes a fixed-size array into s using either a value or pointer unmarshaler.
// Prefer UnmarshalArrayFn or UnmarshalArrayPtrFn on hot paths to avoid interface{} boxing.
func UnmarshalArray[T any](n int, b []byte, s []T, unmarshaler interface{}) (int, error) {
	switch p := unmarshaler.(type) {
	case func(n int, b []byte) (int, T, error):
		return UnmarshalArrayFn[T](n, b, s, p)
	case func(n int, b []byte, v *T) (int, error):
		return UnmarshalArrayPtrFn[T](n, b, s, p)
	default:
		panic("benc: invalid `unmarshaler` provided in `UnmarshalArray`")
	}
}

// SizeByteArray returns the wire-v1 byte length of an n-byte fixed-size array (n).
func SizeByteArray(n int) int {
	return n
}

// MarshalByteArray encodes fixed-size byte array src at offset n in b.
// Panics with ErrBufTooSmall if b lacks capacity for src.
func MarshalByteArray(n int, b []byte, src []byte) int {
	if !hasBytes(b, n, len(src)) {
		panic(ErrBufTooSmall)
	}
	return n + copy(b[n:], src)
}

// UnmarshalByteArray decodes len(dst) raw bytes starting at offset n in b into dst.
// Returns 0 and ErrBufTooSmall if b is truncated.
func UnmarshalByteArray(n int, b []byte, dst []byte) (int, error) {
	if !hasBytes(b, n, len(dst)) {
		return 0, ErrBufTooSmall
	}
	copy(dst, b[n:])
	return n + len(dst), nil
}

// SkipMap skips a wire-v1 map using skipKey and skipValue and verifies the 4-byte
// collection terminator. Panics if either callback is nil; returns 0 on error.
func SkipMap(n int, b []byte, skipKey func(n int, b []byte) (int, error), skipValue func(n int, b []byte) (int, error)) (int, error) {
	if skipKey == nil || skipValue == nil {
		panic("benc: nil map skipper")
	}
	// 1. Unmarshal the number of key-value pairs in the map.
	n, pairCount, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, err
	}
	if _, err = collectionCount(b, n, pairCount, 2, 0); err != nil {
		return 0, err
	}

	// 2. Loop 'pairCount' times, skipping one key and one value in each iteration.
	for i := uint(0); i < pairCount; i++ {
		// Skip the key
		prev := n
		n, err = skipKey(n, b)
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
		// Skip the value
		prev = n
		n, err = skipValue(n, b)
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
	}

	// 3. Finally, skip the 4-byte terminator.
	return checkTerminator(n, b)
}

// SizeMapFn returns the wire-v1 byte length needed to marshal m without interface{} boxing.
func SizeMapFn[K comparable, V any](m map[K]V, kSizer SizeFunc[K], vSizer SizeFunc[V]) (s int) {
	s += 4 + SizeUint(uint(len(m)))
	for k, v := range m {
		s += kSizer(k) + vSizer(v)
	}
	return
}

// SizeMap returns the wire-v1 byte length needed to marshal m using func() int or func(T) int sizers.
// Prefer SizeMapFn on hot paths to avoid interface{} boxing.
func SizeMap[K comparable, V any](m map[K]V, kSizer interface{}, vSizer interface{}) (s int) {
	s += 4 + SizeUint(uint(len(m)))

	for k, v := range m {
		switch p := kSizer.(type) {
		case func() int:
			s += p()
		case func(K) int:
			s += p(k)
		default:
			panic("benc: invalid `kSizer` provided in `SizeMap`")
		}

		switch p := vSizer.(type) {
		case func() int:
			s += p()
		case func(V) int:
			s += p(v)
		default:
			panic("benc: invalid `vSizer` provided in `SizeMap`")
		}
	}
	return
}

// MarshalMap encodes m in wire-v1 format (entry count, key/value pairs, terminator) at offset n in b.
// Panics if b is too small.
func MarshalMap[K comparable, V any](n int, b []byte, m map[K]V, kMarshaler MarshalFunc[K], vMarshaler MarshalFunc[V]) int {
	n = MarshalUint(n, b, uint(len(m)))
	for k, v := range m {
		n = kMarshaler(n, b, k)
		n = vMarshaler(n, b, v)
	}

	u := b[n : n+4]
	_ = u[3]
	u[0] = byte(1)
	u[1] = byte(1)
	u[2] = byte(1)
	u[3] = byte(1)
	return n + 4
}

// UnmarshalMapFn decodes a map using strongly-typed value unmarshalers
// (no interface{} boxing; 0 allocs/op for empty maps). Returns 0 on error, including
// ErrDuplicateKey, ErrVerifyUnmarshal, or ErrInvalidTerminator.
func UnmarshalMapFn[K comparable, V any](n int, b []byte, kFn func(int, []byte) (int, K, error), vFn func(int, []byte) (int, V, error)) (int, map[K]V, error) {
	if kFn == nil || vFn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalMapFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	var k K
	var v V
	s, err := collectionCount(b, n, us, 2, unsafe.Sizeof(k)+unsafe.Sizeof(v)+16)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make(map[K]V, s)
	for range s {
		beforeKey := n
		n, k, err = kFn(n, b)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeKey, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		beforeValue := n
		n, v, err = vFn(n, b)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeValue, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		if _, exists := ts[k]; exists {
			return 0, nil, ErrDuplicateKey
		}
		ts[k] = v
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalMapValPtrFn unmarshals a map with a value-returning key unmarshaler
// and pointer-based value unmarshaler (no interface{} boxing; 0 allocs/op for empty maps).
func UnmarshalMapValPtrFn[K comparable, V any](n int, b []byte, kFn func(int, []byte) (int, K, error), vFn func(int, []byte, *V) (int, error)) (int, map[K]V, error) {
	if kFn == nil || vFn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalMapValPtrFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	var k K
	s, err := collectionCount(b, n, us, 2, unsafe.Sizeof(k)+unsafe.Sizeof(*new(V))+16)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make(map[K]V, s)
	var v V
	for range s {
		beforeKey := n
		n, k, err = kFn(n, b)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeKey, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		var zeroV V
		v = zeroV
		beforeValue := n
		n, err = vFn(n, b, &v)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeValue, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		if _, exists := ts[k]; exists {
			return 0, nil, ErrDuplicateKey
		}
		ts[k] = v
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalMapKeyPtrFn unmarshals a map with a pointer-based key unmarshaler
// and value-returning value unmarshaler (no interface{} boxing; 0 allocs/op for empty maps).
func UnmarshalMapKeyPtrFn[K comparable, V any](n int, b []byte, kFn func(int, []byte, *K) (int, error), vFn func(int, []byte) (int, V, error)) (int, map[K]V, error) {
	if kFn == nil || vFn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalMapKeyPtrFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	var v V
	s, err := collectionCount(b, n, us, 2, unsafe.Sizeof(*new(K))+unsafe.Sizeof(v)+16)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make(map[K]V, s)
	var k K
	for range s {
		var zeroK K
		k = zeroK
		beforeKey := n
		n, err = kFn(n, b, &k)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeKey, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		beforeValue := n
		n, v, err = vFn(n, b)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeValue, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		if _, exists := ts[k]; exists {
			return 0, nil, ErrDuplicateKey
		}
		ts[k] = v
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalMapPtrFn unmarshals a map with pointer-based key and value unmarshalers
// (no interface{} boxing; 0 allocs/op for empty maps).
func UnmarshalMapPtrFn[K comparable, V any](n int, b []byte, kFn func(int, []byte, *K) (int, error), vFn func(int, []byte, *V) (int, error)) (int, map[K]V, error) {
	if kFn == nil || vFn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalMapPtrFn`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	s, err := collectionCount(b, n, us, 2, unsafe.Sizeof(*new(K))+unsafe.Sizeof(*new(V))+16)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make(map[K]V, s)
	var k K
	var v V
	for range s {
		var zeroK K
		k = zeroK
		beforeKey := n
		n, err = kFn(n, b, &k)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeKey, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		var zeroV V
		v = zeroV
		beforeValue := n
		n, err = vFn(n, b, &v)
		if err != nil {
			return 0, nil, err
		}
		if !validProgress(beforeValue, n, b) {
			return 0, nil, ErrVerifyUnmarshal
		}
		if _, exists := ts[k]; exists {
			return 0, nil, ErrDuplicateKey
		}
		ts[k] = v
	}
	n, err = checkTerminator(n, b)
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalMap decodes a map using value or pointer unmarshalers for K and V.
// Prefer UnmarshalMapFn, UnmarshalMapValPtrFn, UnmarshalMapKeyPtrFn, or UnmarshalMapPtrFn
// on hot paths to avoid interface{} boxing.
func UnmarshalMap[K comparable, V any](n int, b []byte, kUnmarshaler interface{}, vUnmarshaler interface{}) (int, map[K]V, error) {
	switch kf := kUnmarshaler.(type) {
	case func(int, []byte) (int, K, error):
		switch vf := vUnmarshaler.(type) {
		case func(int, []byte) (int, V, error):
			return UnmarshalMapFn[K, V](n, b, kf, vf)
		case func(int, []byte, *V) (int, error):
			return UnmarshalMapValPtrFn[K, V](n, b, kf, vf)
		default:
			panic("benc: invalid `vUnmarshaler` provided in `UnmarshalMap`")
		}
	case func(int, []byte, *K) (int, error):
		switch vf := vUnmarshaler.(type) {
		case func(int, []byte) (int, V, error):
			return UnmarshalMapKeyPtrFn[K, V](n, b, kf, vf)
		case func(int, []byte, *V) (int, error):
			return UnmarshalMapPtrFn[K, V](n, b, kf, vf)
		default:
			panic("benc: invalid `vUnmarshaler` provided in `UnmarshalMap`")
		}
	default:
		panic("benc: invalid `kUnmarshaler` provided in `UnmarshalMap`")
	}
}

// SkipByte skips a single byte at offset n in b, returning n+1 or 0 and ErrBufTooSmall.
func SkipByte(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 1) {
		return 0, ErrBufTooSmall
	}
	return n + 1, nil
}

// SizeByte returns the wire-v1 byte length of a byte (1).
func SizeByte() int {
	return 1
}

// MarshalByte writes byt at offset n in b and returns n+1.
// Panics if n is out of bounds.
func MarshalByte(n int, b []byte, byt byte) int {
	b[n] = byt
	return n + 1
}

// UnmarshalByte reads a single byte at offset n in b, returning n+1 or 0 and ErrBufTooSmall.
func UnmarshalByte(n int, b []byte) (int, byte, error) {
	if !hasBytes(b, n, 1) {
		return 0, 0, ErrBufTooSmall
	}
	return n + 1, b[n], nil
}

// SkipBytes skips a length-prefixed byte slice starting at offset n in b.
// Returns 0 and ErrOverflow, ErrDecodeLimit, or ErrBufTooSmall on error.
func SkipBytes(n int, b []byte) (int, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, err
	}
	return n + s, nil
}

// SizeBytes returns the wire-v1 byte length needed to marshal bs.
func SizeBytes(bs []byte) int {
	v := len(bs)
	return v + SizeUint(uint(v))
}

// MarshalBytes writes length-prefixed byte slice bs at offset n in b and returns the new offset.
// Panics with ErrBufTooSmall if b is too small.
func MarshalBytes(n int, b []byte, bs []byte) int {
	l := len(bs)
	if !hasBytes(b, n, SizeUint(uint(l))+l) {
		panic(ErrBufTooSmall)
	}
	n = MarshalUint(n, b, uint(l))
	return n + copy(b[n:], bs)
}

// UnmarshalBytesInto decodes a length-prefixed byte slice into *dst, reusing dst capacity when
// cap(*dst) is sufficient and truncating non-nil *dst to length 0 when the decoded slice is empty.
// Panics if dst is nil; returns 0 and ErrOverflow, ErrDecodeLimit, or ErrBufTooSmall on error.
func UnmarshalBytesInto(n int, b []byte, dst *[]byte) (int, error) {
	if dst == nil {
		panic("benc: nil destination in `UnmarshalBytesInto`")
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, err
	}
	if s == 0 {
		if *dst != nil {
			*dst = (*dst)[:0]
		}
		return n, nil
	}
	var out []byte
	if cap(*dst) >= s {
		out = (*dst)[:s]
	} else {
		out = make([]byte, s)
	}
	copy(out, b[n:n+s])
	*dst = out
	return n + s, nil
}

// UnmarshalBytesCopied decodes a length-prefixed byte slice into a newly allocated copy.
// Returns 0 and ErrOverflow, ErrDecodeLimit, or ErrBufTooSmall on error.
func UnmarshalBytesCopied(n int, b []byte) (int, []byte, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		return n, nil, nil
	}
	cb := make([]byte, s)
	copy(cb, b[n:n+s])
	return n + s, cb, nil
}

// UnmarshalBytesCropped returns a 3-index subslice referencing the marshalled byte payload
// inside b without allocating or copying. Callers must not mutate or reuse b while the
// returned slice remains in use (the full slice capacity prevents append from clobbering b).
// Returns 0 and ErrOverflow, ErrDecodeLimit, or ErrBufTooSmall on error.
func UnmarshalBytesCropped(n int, b []byte) (int, []byte, error) {
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		return 0, nil, err
	}
	s, err := payloadLength(b, n, us)
	if err != nil {
		return 0, nil, err
	}
	if s == 0 {
		return n, nil, nil
	}
	return n + s, b[n : n+s : n+s], nil
}

var maxVarintLenMap = map[int]int{
	64: binary.MaxVarintLen64,
	32: binary.MaxVarintLen32,
}

var maxVarintLen = maxVarintLenMap[strconv.IntSize]
var maxVarintLastByte = byte((1 << (strconv.IntSize - 7*(maxVarintLen-1))) - 1)

// SkipVarint skips a native-width unsigned LEB128 varint starting at offset n in buf.
// Returns 0 and ErrOverflow or ErrBufTooSmall on error.
func SkipVarint(n int, buf []byte) (int, error) {
	if !hasBytes(buf, n, 0) {
		return 0, ErrBufTooSmall
	}
	for i, b := range buf[n:] {
		if i == maxVarintLen {
			return 0, ErrOverflow
		}
		if b < 0x80 {
			if i == maxVarintLen-1 && b > maxVarintLastByte {
				return 0, ErrOverflow
			}
			return n + i + 1, nil
		}
	}
	return 0, ErrBufTooSmall
}

// SizeInt returns the wire-v1 byte length of ZigZag varint sv.
func SizeInt(sv int) int {
	return SizeUint(uint(encodeZigZag(sv)))
}

// MarshalInt writes ZigZag varint sv at offset n in b and returns the new offset.
// Panics if b is too small.
func MarshalInt(n int, b []byte, sv int) int {
	v := uint(encodeZigZag(sv))
	if v < 0x80 {
		b[n] = byte(v)
		return n + 1
	}
	i := n
	for v >= 0x80 {
		b[i] = byte(v) | 0x80
		v >>= 7
		i++
	}
	b[i] = byte(v)
	return i + 1
}

// UnmarshalInt decodes a ZigZag varint starting at offset n in buf.
// Returns 0 and ErrOverflow or ErrBufTooSmall on error.
func UnmarshalInt(n int, buf []byte) (int, int, error) {
	if uint(n) < uint(len(buf)) {
		if b0 := buf[n]; b0 < 0x80 {
			return n + 1, int(b0>>1) ^ -int(b0&1), nil
		}
	}
	return unmarshalIntSlow(n, buf)
}

func unmarshalIntSlow(n int, buf []byte) (int, int, error) {
	if !hasBytes(buf, n, 0) {
		return 0, 0, ErrBufTooSmall
	}
	var x uint
	var s uint
	for i, b := range buf[n:] {
		if i == maxVarintLen {
			return 0, 0, ErrOverflow
		}
		if b < 0x80 {
			if i == maxVarintLen-1 && b > maxVarintLastByte {
				return 0, 0, ErrOverflow
			}
			return n + i + 1, int(decodeZigZag(x | uint(b)<<s)), nil
		}
		x |= uint(b&0x7f) << s
		s += 7
	}
	return 0, 0, ErrBufTooSmall
}

// SkipUint skips a varint-encoded uint starting at offset n in b.
// Returns 0 and ErrOverflow or ErrBufTooSmall on error.
func SkipUint(n int, b []byte) (int, error) {
	return SkipVarint(n, b)
}

// SizeUint returns the wire-v1 byte length of varint v.
func SizeUint(v uint) int {
	return (bits.Len(v|1)*9 + 64) >> 6
}

// MarshalUint writes varint-encoded v at offset n in b and returns the new offset.
// Panics if b is too small.
func MarshalUint(n int, b []byte, v uint) int {
	if v < 0x80 {
		b[n] = byte(v)
		return n + 1
	}
	i := n
	for v >= 0x80 {
		b[i] = byte(v) | 0x80
		v >>= 7
		i++
	}
	b[i] = byte(v)
	return i + 1
}

// UnmarshalUint decodes a varint-encoded uint starting at offset n in buf.
// Returns 0 and ErrOverflow or ErrBufTooSmall on error.
func UnmarshalUint(n int, buf []byte) (int, uint, error) {
	if uint(n) < uint(len(buf)) {
		if b0 := buf[n]; b0 < 0x80 {
			return n + 1, uint(b0), nil
		}
	}
	return unmarshalUintSlow(n, buf)
}

func unmarshalUintSlow(n int, buf []byte) (int, uint, error) {
	if !hasBytes(buf, n, 0) {
		return 0, 0, ErrBufTooSmall
	}
	var x uint
	var s uint
	for i, b := range buf[n:] {
		if i == maxVarintLen {
			return 0, 0, ErrOverflow
		}
		if b < 0x80 {
			if i == maxVarintLen-1 && b > maxVarintLastByte {
				return 0, 0, ErrOverflow
			}
			return n + i + 1, x | uint(b)<<s, nil
		}
		x |= uint(b&0x7f) << s
		s += 7
	}
	return 0, 0, ErrBufTooSmall
}

// SkipUintptr skips a varint-encoded uintptr starting at offset n in b.
func SkipUintptr(n int, b []byte) (int, error) {
	return SkipUint(n, b)
}

// SizeUintptr returns the wire-v1 byte length of varint-encoded v.
func SizeUintptr(v uintptr) int {
	return SizeUint(uint(v))
}

// MarshalUintptr writes varint-encoded v at offset n in b and returns the new offset.
// Panics if b is too small.
func MarshalUintptr(n int, b []byte, v uintptr) int {
	return MarshalUint(n, b, uint(v))
}

// UnmarshalUintptr decodes a varint-encoded uintptr starting at offset n in b.
// Returns 0 and ErrOverflow or ErrBufTooSmall on error.
func UnmarshalUintptr(n int, b []byte) (int, uintptr, error) {
	n, v, err := UnmarshalUint(n, b)
	return n, uintptr(v), err
}

// SkipUint64 skips a little-endian uint64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func SkipUint64(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 8) {
		return 0, ErrBufTooSmall
	}
	return n + 8, nil
}

// SizeUint64 returns the wire-v1 byte length of a uint64 (8).
func SizeUint64(_ uint64) int {
	return 8
}

// MarshalUint64 encodes little-endian v at offset n in b and returns n+8.
func MarshalUint64(n int, b []byte, v uint64) int {
	u := b[n : n+8]
	_ = u[7]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	u[2] = byte(v >> 16)
	u[3] = byte(v >> 24)
	u[4] = byte(v >> 32)
	u[5] = byte(v >> 40)
	u[6] = byte(v >> 48)
	u[7] = byte(v >> 56)
	return n + 8
}

// UnmarshalUint64 decodes a little-endian uint64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func UnmarshalUint64(n int, b []byte) (int, uint64, error) {
	if !hasBytes(b, n, 8) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+8]
	_ = u[7]
	v := uint64(u[0]) | uint64(u[1])<<8 | uint64(u[2])<<16 | uint64(u[3])<<24 |
		uint64(u[4])<<32 | uint64(u[5])<<40 | uint64(u[6])<<48 | uint64(u[7])<<56
	return n + 8, v, nil
}

// SkipUint32 skips a little-endian uint32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func SkipUint32(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 4) {
		return 0, ErrBufTooSmall
	}
	return n + 4, nil
}

// SizeUint32 returns the wire-v1 byte length of a uint32 (4).
func SizeUint32(_ uint32) int {
	return 4
}

// MarshalUint32 encodes little-endian v at offset n in b and returns n+4.
func MarshalUint32(n int, b []byte, v uint32) int {
	u := b[n : n+4]
	_ = u[3]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	u[2] = byte(v >> 16)
	u[3] = byte(v >> 24)
	return n + 4
}

// UnmarshalUint32 decodes a little-endian uint32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func UnmarshalUint32(n int, b []byte) (int, uint32, error) {
	if !hasBytes(b, n, 4) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+4]
	_ = u[3]
	v := uint32(u[0]) | uint32(u[1])<<8 | uint32(u[2])<<16 | uint32(u[3])<<24
	return n + 4, v, nil
}

// SkipUint16 skips a little-endian uint16 starting at offset n in b, returning n+2 or 0 and ErrBufTooSmall.
func SkipUint16(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 2) {
		return 0, ErrBufTooSmall
	}
	return n + 2, nil
}

// SizeUint16 returns the wire-v1 byte length of a uint16 (2).
func SizeUint16(_ uint16) int {
	return 2
}

// MarshalUint16 encodes little-endian v at offset n in b and returns n+2.
func MarshalUint16(n int, b []byte, v uint16) int {
	u := b[n : n+2]
	_ = u[1]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	return n + 2
}

// UnmarshalUint16 decodes a little-endian uint16 starting at offset n in b, returning n+2 or 0 and ErrBufTooSmall.
func UnmarshalUint16(n int, b []byte) (int, uint16, error) {
	if !hasBytes(b, n, 2) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+2]
	_ = u[1]
	v := uint16(u[0]) | uint16(u[1])<<8
	return n + 2, v, nil
}

// SkipInt64 skips a little-endian int64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func SkipInt64(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 8) {
		return 0, ErrBufTooSmall
	}
	return n + 8, nil
}

// SizeInt64 returns the wire-v1 byte length of an int64 (8).
func SizeInt64(_ int64) int {
	return 8
}

// MarshalInt64 encodes little-endian v at offset n in b and returns n+8.
func MarshalInt64(n int, b []byte, v int64) int {
	u := b[n : n+8]
	_ = u[7]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	u[2] = byte(v >> 16)
	u[3] = byte(v >> 24)
	u[4] = byte(v >> 32)
	u[5] = byte(v >> 40)
	u[6] = byte(v >> 48)
	u[7] = byte(v >> 56)
	return n + 8
}

// UnmarshalInt64 decodes a little-endian int64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func UnmarshalInt64(n int, b []byte) (int, int64, error) {
	if !hasBytes(b, n, 8) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+8]
	_ = u[7]
	v := int64(u[0]) | int64(u[1])<<8 | int64(u[2])<<16 | int64(u[3])<<24 |
		int64(u[4])<<32 | int64(u[5])<<40 | int64(u[6])<<48 | int64(u[7])<<56
	return n + 8, v, nil
}

// SkipInt32 skips a little-endian int32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func SkipInt32(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 4) {
		return 0, ErrBufTooSmall
	}
	return n + 4, nil
}

// SizeInt32 returns the wire-v1 byte length of an int32 (4).
func SizeInt32(_ int32) int {
	return 4
}

// MarshalInt32 encodes little-endian v at offset n in b and returns n+4.
func MarshalInt32(n int, b []byte, v int32) int {
	u := b[n : n+4]
	_ = u[3]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	u[2] = byte(v >> 16)
	u[3] = byte(v >> 24)
	return n + 4
}

// UnmarshalInt32 decodes a little-endian int32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func UnmarshalInt32(n int, b []byte) (int, int32, error) {
	if !hasBytes(b, n, 4) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+4]
	_ = u[3]
	v := int32(u[0]) | int32(u[1])<<8 | int32(u[2])<<16 | int32(u[3])<<24
	return n + 4, v, nil
}

// SkipInt16 skips a little-endian int16 starting at offset n in b, returning n+2 or 0 and ErrBufTooSmall.
func SkipInt16(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 2) {
		return 0, ErrBufTooSmall
	}
	return n + 2, nil
}

// SizeInt16 returns the wire-v1 byte length of an int16 (2).
func SizeInt16(_ int16) int {
	return 2
}

// MarshalInt16 encodes little-endian v at offset n in b and returns n+2.
func MarshalInt16(n int, b []byte, v int16) int {
	u := b[n : n+2]
	_ = u[1]
	u[0] = byte(v)
	u[1] = byte(v >> 8)
	return n + 2
}

// UnmarshalInt16 decodes a little-endian int16 starting at offset n in b, returning n+2 or 0 and ErrBufTooSmall.
func UnmarshalInt16(n int, b []byte) (int, int16, error) {
	if !hasBytes(b, n, 2) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+2]
	_ = u[1]
	v := int16(u[0]) | int16(u[1])<<8
	return n + 2, v, nil
}

// SkipInt8 skips an int8 starting at offset n in b, returning n+1 or 0 and ErrBufTooSmall.
func SkipInt8(n int, b []byte) (int, error) {
	return SkipByte(n, b)
}

// SizeInt8 returns the wire-v1 byte length of an int8 (1).
func SizeInt8(_ int8) int {
	return 1
}

// MarshalInt8 encodes v at offset n in b and returns n+1.
func MarshalInt8(n int, b []byte, v int8) int {
	return MarshalByte(n, b, byte(v))
}

// UnmarshalInt8 decodes an int8 starting at offset n in b, returning n+1 or 0 and ErrBufTooSmall.
func UnmarshalInt8(n int, b []byte) (int, int8, error) {
	n, bi8, err := UnmarshalByte(n, b)
	if err != nil {
		return 0, -1, err
	}

	return n, int8(bi8), err
}

// SkipFloat64 skips an IEEE 754 little-endian float64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func SkipFloat64(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 8) {
		return 0, ErrBufTooSmall
	}
	return n + 8, nil
}

// SizeFloat64 returns the wire-v1 byte length of a float64 (8).
func SizeFloat64(_ float64) int {
	return 8
}

// MarshalFloat64 encodes IEEE 754 little-endian v at offset n in b and returns n+8.
func MarshalFloat64(n int, b []byte, v float64) int {
	v64 := math.Float64bits(v)
	u := b[n : n+8]
	_ = u[7]
	u[0] = byte(v64)
	u[1] = byte(v64 >> 8)
	u[2] = byte(v64 >> 16)
	u[3] = byte(v64 >> 24)
	u[4] = byte(v64 >> 32)
	u[5] = byte(v64 >> 40)
	u[6] = byte(v64 >> 48)
	u[7] = byte(v64 >> 56)
	return n + 8
}

// UnmarshalFloat64 decodes an IEEE 754 little-endian float64 starting at offset n in b, returning n+8 or 0 and ErrBufTooSmall.
func UnmarshalFloat64(n int, b []byte) (int, float64, error) {
	if !hasBytes(b, n, 8) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+8]
	_ = u[7]
	v := uint64(u[0]) | uint64(u[1])<<8 | uint64(u[2])<<16 | uint64(u[3])<<24 |
		uint64(u[4])<<32 | uint64(u[5])<<40 | uint64(u[6])<<48 | uint64(u[7])<<56
	return n + 8, math.Float64frombits(v), nil
}

// SkipFloat32 skips an IEEE 754 little-endian float32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func SkipFloat32(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 4) {
		return 0, ErrBufTooSmall
	}
	return n + 4, nil
}

// SizeFloat32 returns the wire-v1 byte length of a float32 (4).
func SizeFloat32(_ float32) int {
	return 4
}

// MarshalFloat32 encodes IEEE 754 little-endian v at offset n in b and returns n+4.
func MarshalFloat32(n int, b []byte, v float32) int {
	v32 := math.Float32bits(v)
	u := b[n : n+4]
	_ = u[3]
	u[0] = byte(v32)
	u[1] = byte(v32 >> 8)
	u[2] = byte(v32 >> 16)
	u[3] = byte(v32 >> 24)
	return n + 4
}

// UnmarshalFloat32 decodes an IEEE 754 little-endian float32 starting at offset n in b, returning n+4 or 0 and ErrBufTooSmall.
func UnmarshalFloat32(n int, b []byte) (int, float32, error) {
	if !hasBytes(b, n, 4) {
		return 0, 0, ErrBufTooSmall
	}
	u := b[n : n+4]
	_ = u[3]
	v := uint32(u[0]) | uint32(u[1])<<8 | uint32(u[2])<<16 | uint32(u[3])<<24
	return n + 4, math.Float32frombits(v), nil
}

// SkipBool validates and skips a wire-v1 boolean byte (0x00 or 0x01) at offset n in b.
// Returns 0 and ErrBufTooSmall or ErrInvalidBool on error.
func SkipBool(n int, b []byte) (int, error) {
	if !hasBytes(b, n, 1) {
		return 0, ErrBufTooSmall
	}
	if b[n] > 1 {
		return 0, ErrInvalidBool
	}
	return n + 1, nil
}

// SizeBool returns the wire-v1 byte length of a bool (1).
func SizeBool(_ bool) int {
	return 1
}

// MarshalBool encodes v as 0x00 or 0x01 at offset n in b and returns n+1.
func MarshalBool(n int, b []byte, v bool) int {
	var i byte
	if v {
		i = 1
	}
	b[n] = i
	return n + 1
}

// UnmarshalBool decodes a wire-v1 boolean byte (0x00 or 0x01) starting at offset n in b.
// Returns 0 and ErrBufTooSmall or ErrInvalidBool on error.
func UnmarshalBool(n int, b []byte) (int, bool, error) {
	if !hasBytes(b, n, 1) {
		return 0, false, ErrBufTooSmall
	}
	if b[n] > 1 {
		return 0, false, ErrInvalidBool
	}
	return n + 1, uint8(b[n]) == 1, nil
}

func encodeZigZag[T constraints.Signed](t T) T {
	if t < 0 {
		return ^(t << 1)
	}
	return t << 1
}

func decodeZigZag[T constraints.Unsigned](t T) T {
	if t&1 == 1 {
		return ^(t >> 1)
	}
	return t >> 1
}

// SkipTime skips an 8-byte signed Unix-nanosecond timestamp starting at offset n in b.
// Returns n+8 or 0 and ErrBufTooSmall.
func SkipTime(n int, b []byte) (int, error) {
	return SkipInt64(n, b)
}

// SizeTime returns the wire-v1 byte length of a time.Time (8).
func SizeTime() int {
	return 8 // int64 for UnixNano
}

const zeroTimeSentinel int64 = math.MinInt64

var (
	minUnixNanoTime = time.Unix(0, math.MinInt64+1)
	maxUnixNanoTime = time.Unix(0, math.MaxInt64)
)

// MarshalTime encodes t as signed 64-bit little-endian Unix nanoseconds at offset n in b.
// Zero time.Time{} is encoded as math.MinInt64.
// Panics if non-zero t is outside [time.Unix(0, math.MinInt64+1), time.Unix(0, math.MaxInt64)] or b is too small.
func MarshalTime(n int, b []byte, t time.Time) int {
	if t.IsZero() {
		return MarshalInt64(n, b, zeroTimeSentinel)
	}
	if t.Before(minUnixNanoTime) || t.After(maxUnixNanoTime) {
		panic("benc: time exceeds signed 64-bit Unix nanoseconds")
	}
	return MarshalInt64(n, b, t.UnixNano())
}

// UnmarshalTime decodes a signed 64-bit Unix-nanosecond timestamp starting at offset n in b,
// returning time.Time{} for math.MinInt64, time.Unix(0, nano) otherwise, or 0 and ErrBufTooSmall on error.
func UnmarshalTime(n int, b []byte) (int, time.Time, error) {
	n, nano, err := UnmarshalInt64(n, b)
	if err != nil {
		return n, time.Time{}, err
	}
	if nano == zeroTimeSentinel {
		return n, time.Time{}, nil
	}
	return n, time.Unix(0, nano), nil
}

// SkipPointer skips a nullable pointer field by reading its 1-byte presence flag and,
// if present, invoking skipElement. Panics if present and skipElement is nil.
func SkipPointer(n int, b []byte, skipElement func(n int, b []byte) (int, error)) (int, error) {
	// 1. Unmarshal the boolean flag that indicates if a value is present.
	n, hasValue, err := UnmarshalBool(n, b)
	if err != nil {
		return 0, err
	}

	// 2. If a value was marshalled (hasValue is true), skip it.
	if hasValue {
		if skipElement == nil {
			panic("benc: nil pointer skipper")
		}
		prev := n
		n, err = skipElement(n, b)
		if err != nil {
			return 0, err
		}
		if !validProgress(prev, n, b) {
			return 0, ErrVerifyUnmarshal
		}
		return n, nil
	}

	// 3. If no value was marshalled, we're done.
	return n, nil
}

// SizePointer returns the wire-v1 byte length of nullable pointer v (1 byte when nil,
// or 1 + sizeFn(*v) when non-nil).
func SizePointer[T any](v *T, sizeFn SizeFunc[T]) int {
	if v != nil {
		return SizeBool(false) + sizeFn(*v)
	}
	return SizeBool(false)
}

// MarshalPointer encodes a 1-byte presence bool followed by *v (when non-nil) at offset n in b.
func MarshalPointer[T any](n int, b []byte, v *T, marshalFn MarshalFunc[T]) int {
	n = MarshalBool(n, b, v != nil)

	if v != nil {
		n = marshalFn(n, b, *v)
	}

	return n
}

// UnmarshalPointerFn unmarshals a pointer field without interface{} boxing (0 allocs/op when nil).
func UnmarshalPointerFn[T any](n int, b []byte, fn func(int, []byte) (int, T, error)) (int, *T, error) {
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalPointerFn`")
	}
	n, hasValue, err := UnmarshalBool(n, b)
	if err != nil {
		return 0, nil, err
	}
	if !hasValue {
		return n, nil, nil
	}
	var t T
	prev := n
	n, t, err = fn(n, b)
	if err != nil {
		return 0, nil, err
	}
	if !validProgress(prev, n, b) {
		return 0, nil, ErrVerifyUnmarshal
	}
	return n, &t, nil
}

// UnmarshalPointerPtrFn unmarshals a pointer field using a pointer unmarshaler without interface{} boxing (0 allocs/op when nil).
func UnmarshalPointerPtrFn[T any](n int, b []byte, fn func(int, []byte, *T) (int, error)) (int, *T, error) {
	if fn == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalPointerPtrFn`")
	}
	n, hasValue, err := UnmarshalBool(n, b)
	if err != nil {
		return 0, nil, err
	}
	if !hasValue {
		return n, nil, nil
	}
	var t T
	prev := n
	n, err = fn(n, b, &t)
	if err != nil {
		return 0, nil, err
	}
	if !validProgress(prev, n, b) {
		return 0, nil, ErrVerifyUnmarshal
	}
	return n, &t, nil
}

// UnmarshalPointer decodes a nullable pointer field using either a value or pointer unmarshaler.
// Prefer UnmarshalPointerFn or UnmarshalPointerPtrFn on hot paths to avoid interface{} boxing.
func UnmarshalPointer[T any](n int, b []byte, unmarshaler interface{}) (int, *T, error) {
	switch p := unmarshaler.(type) {
	case func(n int, b []byte) (int, T, error):
		return UnmarshalPointerFn[T](n, b, p)
	case func(n int, b []byte, v *T) (int, error):
		return UnmarshalPointerPtrFn[T](n, b, p)
	default:
		panic("benc: invalid `unmarshaler` provided in `UnmarshalPointer`")
	}
}
