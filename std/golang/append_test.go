package bstd

import (
	"bytes"
	"errors"
	"math"
	"testing"
	"time"
)

func refSizeUint(v uint) int {
	i := 0
	for v >= 0x80 {
		v >>= 7
		i++
	}
	return i + 1
}

func TestSizeVarintExact(t *testing.T) {
	vals := []uint{0, 1, 2, 63, 64, 127, 128, 129, 255, 256}
	for shift := 7; shift < 64; shift += 7 {
		base := uint(1) << shift
		vals = append(vals, base-1, base, base+1)
	}
	vals = append(vals, ^uint(0)>>1, (^uint(0)>>1)+1, ^uint(0)-1, ^uint(0))
	for _, v := range vals {
		if got, want := SizeUint(v), refSizeUint(v); got != want {
			t.Fatalf("SizeUint(%#x) = %d, want %d", v, got, want)
		}
	}

	svals := []int{0, 1, -1, 63, -64, 64, -65, math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64}
	for _, sv := range svals {
		if got, want := SizeInt(sv), refSizeUint(uint(encodeZigZag(sv))); got != want {
			t.Fatalf("SizeInt(%d) = %d, want %d", sv, got, want)
		}
	}
}

func TestVarintFastPathAndEdges(t *testing.T) {
	buf := make([]byte, 32)
	for _, u := range []uint{0, 1, 127, 128, 16383, 16384, ^uint(0) >> 1, ^uint(0)} {
		n := MarshalUint(0, buf, u)
		if n != SizeUint(u) {
			t.Fatalf("MarshalUint(%#x) len=%d, want %d", u, n, SizeUint(u))
		}
		end, got, err := UnmarshalUint(0, buf[:n])
		if err != nil || end != n || got != u {
			t.Fatalf("UnmarshalUint(%#x) got (%d, %#x, %v)", u, end, got, err)
		}
	}

	for _, sv := range []int{0, 1, -1, 63, -64, 64, -65, 8191, -8192, math.MaxInt, math.MinInt} {
		n := MarshalInt(0, buf, sv)
		if n != SizeInt(sv) {
			t.Fatalf("MarshalInt(%d) len=%d, want %d", sv, n, SizeInt(sv))
		}
		end, got, err := UnmarshalInt(0, buf[:n])
		if err != nil || end != n || got != sv {
			t.Fatalf("UnmarshalInt(%d) got (%d, %d, %v)", sv, end, got, err)
		}
	}

	if _, _, err := UnmarshalUint(0, nil); !errors.Is(err, ErrBufTooSmall) {
		t.Fatalf("empty UnmarshalUint err = %v", err)
	}
	if _, _, err := UnmarshalInt(-1, buf); !errors.Is(err, ErrBufTooSmall) {
		t.Fatalf("negative offset UnmarshalInt err = %v", err)
	}
	over := make([]byte, maxVarintLen+1)
	for i := range maxVarintLen {
		over[i] = 0xff
	}
	over[maxVarintLen] = 0x01
	if _, _, err := UnmarshalUint(0, over); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overflow UnmarshalUint err = %v", err)
	}
	if _, _, err := UnmarshalInt(0, over); !errors.Is(err, ErrOverflow) {
		t.Fatalf("overflow UnmarshalInt err = %v", err)
	}
}

func TestAppendParity(t *testing.T) {
	tv := time.Unix(-1, 999999999)
	fixed := []byte{1, 2, 3}
	bs := []byte{0, 255, 42}
	s := "A\x00B"

	sz := SizeBool(true) + SizeByte() + SizeInt8(-42) + SizeInt16(-1234) + SizeInt32(-123456) + SizeInt64(math.MinInt64) +
		SizeUint16(65000) + SizeUint32(4000000000) + SizeUint64(math.MaxUint64) +
		SizeFloat32(-12.5) + SizeFloat64(12345.625) + SizeUint(300) + SizeInt(-7) + SizeUintptr(9001) +
		SizeTime() + SizeString(s) + SizeBytes(bs) + SizeByteArray(len(fixed)) + 4
	want := make([]byte, sz)
	n := 0
	n = MarshalBool(n, want, true)
	n = MarshalByte(n, want, 201)
	n = MarshalInt8(n, want, -42)
	n = MarshalInt16(n, want, -1234)
	n = MarshalInt32(n, want, -123456)
	n = MarshalInt64(n, want, math.MinInt64)
	n = MarshalUint16(n, want, 65000)
	n = MarshalUint32(n, want, 4000000000)
	n = MarshalUint64(n, want, math.MaxUint64)
	n = MarshalFloat32(n, want, -12.5)
	n = MarshalFloat64(n, want, 12345.625)
	n = MarshalUint(n, want, 300)
	n = MarshalInt(n, want, -7)
	n = MarshalUintptr(n, want, 9001)
	n = MarshalTime(n, want, tv)
	n = MarshalString(n, want, s)
	n = MarshalBytes(n, want, bs)
	n = MarshalByteArray(n, want, fixed)
	n = MarshalTerminator(n, want)
	if n != sz {
		t.Fatalf("Marshal wrote %d != %d", n, sz)
	}

	got := Grow(nil, sz)
	got = AppendBool(got, true)
	got = AppendByte(got, 201)
	got = AppendInt8(got, -42)
	got = AppendInt16(got, -1234)
	got = AppendInt32(got, -123456)
	got = AppendInt64(got, math.MinInt64)
	got = AppendUint16(got, 65000)
	got = AppendUint32(got, 4000000000)
	got = AppendUint64(got, math.MaxUint64)
	got = AppendFloat32(got, -12.5)
	got = AppendFloat64(got, 12345.625)
	got = AppendUint(got, 300)
	got = AppendInt(got, -7)
	got = AppendUintptr(got, 9001)
	got = AppendTime(got, tv)
	got = AppendString(got, s)
	got = AppendBytes(got, bs)
	got = AppendByteArray(got, fixed)
	got = AppendTerminator(got)

	if !bytes.Equal(got, want) {
		t.Fatalf("Append mismatch:\ngot:  %x\nwant: %x", got, want)
	}

	defer func() {
		if recover() == nil {
			t.Fatal("AppendString accepted invalid UTF-8")
		}
	}()
	_ = AppendString(nil, "\xff\xfe")
}

func TestUnmarshalBytesInto(t *testing.T) {
	var dst []byte
	buf := AppendBytes(nil, []byte{1, 2, 3, 4})
	n, err := UnmarshalBytesInto(0, buf, &dst)
	if err != nil || n != len(buf) || !bytes.Equal(dst, []byte{1, 2, 3, 4}) {
		t.Fatalf("initial decode got (%d, %x, %v)", n, dst, err)
	}

	// Empty payload preserves existing capacity.
	empty := AppendBytes(nil, nil)
	oldCap := cap(dst)
	n, err = UnmarshalBytesInto(0, empty, &dst)
	if err != nil || n != len(empty) || len(dst) != 0 || cap(dst) != oldCap {
		t.Fatalf("empty reuse got len=%d cap=%d (want cap %d) err=%v", len(dst), cap(dst), oldCap, err)
	}

	// Larger payload grows capacity.
	big := AppendBytes(nil, []byte{9, 8, 7, 6, 5, 4, 3, 2, 1})
	n, err = UnmarshalBytesInto(0, big, &dst)
	if err != nil || n != len(big) || !bytes.Equal(dst, []byte{9, 8, 7, 6, 5, 4, 3, 2, 1}) {
		t.Fatalf("grow decode got (%d, %x, %v)", n, dst, err)
	}

	// Truncated input leaves dst untouched.
	prev := append([]byte(nil), dst...)
	if _, err := UnmarshalBytesInto(0, big[:len(big)-1], &dst); !errors.Is(err, ErrBufTooSmall) || !bytes.Equal(dst, prev) {
		t.Fatalf("error mutated dst or wrong err: %v %x", err, dst)
	}
}
