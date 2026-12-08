package bstd

import (
	"encoding/binary"
	"math"
	"slices"
	"time"
	"unicode/utf8"
)

// Grow ensures b has spare capacity for at least n additional bytes without modifying len(b).
// When reusing a buffer across AppendMarshal calls, pass b[:0] so spare capacity is retained.
func Grow(b []byte, n int) []byte {
	return slices.Grow(b, n)
}

// AppendTerminator appends the wire-v1 4-byte collection terminator (01 01 01 01) to b.
func AppendTerminator(b []byte) []byte {
	return append(b, 1, 1, 1, 1)
}

// AppendBool appends a wire-v1 boolean encoded as 0x00 or 0x01.
func AppendBool(b []byte, v bool) []byte {
	if v {
		return append(b, 1)
	}
	return append(b, 0)
}

// AppendByte appends a single byte in wire-v1 format.
func AppendByte(b []byte, v byte) []byte {
	return append(b, v)
}

// AppendInt8 appends a wire-v1 signed 8-bit integer.
func AppendInt8(b []byte, v int8) []byte {
	return append(b, byte(v))
}

// AppendInt16 appends a wire-v1 little-endian signed 16-bit integer.
func AppendInt16(b []byte, v int16) []byte {
	return binary.LittleEndian.AppendUint16(b, uint16(v))
}

// AppendInt32 appends a wire-v1 little-endian signed 32-bit integer.
func AppendInt32(b []byte, v int32) []byte {
	return binary.LittleEndian.AppendUint32(b, uint32(v))
}

// AppendInt64 appends a wire-v1 little-endian signed 64-bit integer.
func AppendInt64(b []byte, v int64) []byte {
	return binary.LittleEndian.AppendUint64(b, uint64(v))
}

// AppendUint16 appends a wire-v1 little-endian unsigned 16-bit integer.
func AppendUint16(b []byte, v uint16) []byte {
	return binary.LittleEndian.AppendUint16(b, v)
}

// AppendUint32 appends a wire-v1 little-endian unsigned 32-bit integer.
func AppendUint32(b []byte, v uint32) []byte {
	return binary.LittleEndian.AppendUint32(b, v)
}

// AppendUint64 appends a wire-v1 little-endian unsigned 64-bit integer.
func AppendUint64(b []byte, v uint64) []byte {
	return binary.LittleEndian.AppendUint64(b, v)
}

// AppendFloat32 appends a wire-v1 IEEE 754 little-endian 32-bit float.
func AppendFloat32(b []byte, v float32) []byte {
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
}

// AppendFloat64 appends a wire-v1 IEEE 754 little-endian 64-bit float.
func AppendFloat64(b []byte, v float64) []byte {
	return binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
}

// AppendUint appends a wire-v1 LEB128 varint-encoded unsigned integer.
func AppendUint(b []byte, v uint) []byte {
	if v < 0x80 {
		return append(b, byte(v))
	}
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// AppendInt appends a wire-v1 ZigZag varint-encoded signed integer.
func AppendInt(b []byte, sv int) []byte {
	return AppendUint(b, uint(encodeZigZag(sv)))
}

// AppendUintptr appends a wire-v1 varint-encoded uintptr.
func AppendUintptr(b []byte, v uintptr) []byte {
	return AppendUint(b, uint(v))
}

// AppendTime appends t encoded as signed 64-bit little-endian Unix nanoseconds.
// Panics if t exceeds [time.Unix(0, math.MinInt64), time.Unix(0, math.MaxInt64)].
func AppendTime(b []byte, t time.Time) []byte {
	if t.Before(time.Unix(0, math.MinInt64)) || t.After(time.Unix(0, math.MaxInt64)) {
		panic("benc: time exceeds signed 64-bit Unix nanoseconds")
	}
	return AppendInt64(b, t.UnixNano())
}

// AppendString validates UTF-8 and appends a wire-v1 length-prefixed string.
// Panics with ErrInvalidUTF8 if s contains invalid UTF-8.
func AppendString(b []byte, s string) []byte {
	if !utf8.ValidString(s) {
		panic(ErrInvalidUTF8)
	}
	b = AppendUint(b, uint(len(s)))
	return append(b, s...)
}

// AppendBytes appends a wire-v1 length-prefixed byte slice.
func AppendBytes(b []byte, src []byte) []byte {
	b = AppendUint(b, uint(len(src)))
	return append(b, src...)
}

// AppendByteArray appends raw fixed-size byte array contents in wire-v1 format.
func AppendByteArray(b []byte, src []byte) []byte {
	return append(b, src...)
}
