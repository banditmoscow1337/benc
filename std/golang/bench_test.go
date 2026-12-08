package bstd

import (
	"testing"
	"time"
)

func unmarshalInt32Depth(n int, b []byte, _ *DecodeDepth) (int, int32, error) {
	return UnmarshalInt32(n, b)
}

func skipInt32Depth(n int, b []byte, _ *DecodeDepth) (int, error) {
	return SkipInt32(n, b)
}

func skipStringDepth(n int, b []byte, _ *DecodeDepth) (int, error) {
	return SkipString(n, b)
}

func skipInt32Plain(n int, b []byte) (int, error) {
	return SkipInt32(n, b)
}

func skipStringPlain(n int, b []byte) (int, error) {
	return SkipString(n, b)
}

func TestZeroAllocs(t *testing.T) {
	// Skip under -race because race instrumentation can disable inlining or track synthetic metadata.
	var (
		sv     = "hello world"
		bsv    = []byte{1, 2, 3, 4, 5, 6, 7, 8}
		arr4   = [4]int32{-10, 0, 10, 20}
		slice4 = []int32{-10, 0, 10, 20}
		mp     = map[string]int32{"alpha": 1, "beta": -2}
		ptrV   = int32(42)
		nilPtr *int32
		tv     = time.Unix(123456789, 123)
		fixedB = [3]byte{7, 8, 9}
	)

	assertZero := func(name string, fn func()) {
		t.Helper()
		allocs := testing.AllocsPerRun(1000, fn)
		if allocs != 0 {
			t.Fatalf("%s allocated %.2f allocs/op, want 0", name, allocs)
		}
	}

	primBuf := make([]byte, 128)
	assertZero("Size+MarshalPrimitives", func() {
		sz := SizeBool(true) + SizeByte() + SizeInt(-7) + SizeUint(300) + SizeUintptr(9001) +
			SizeInt8(-42) + SizeInt16(-1234) + SizeInt32(-123456) + SizeInt64(-9999999999) +
			SizeUint16(65000) + SizeUint32(4000000000) + SizeUint64(18446744073709551615) +
			SizeFloat32(-12.5) + SizeFloat64(12345.625) + SizeTime()
		if sz > len(primBuf) {
			t.Fatal("primBuf too small")
		}
		n := 0
		n = MarshalBool(n, primBuf, true)
		n = MarshalByte(n, primBuf, 201)
		n = MarshalInt(n, primBuf, -7)
		n = MarshalUint(n, primBuf, 300)
		n = MarshalUintptr(n, primBuf, 9001)
		n = MarshalInt8(n, primBuf, -42)
		n = MarshalInt16(n, primBuf, -1234)
		n = MarshalInt32(n, primBuf, -123456)
		n = MarshalInt64(n, primBuf, -9999999999)
		n = MarshalUint16(n, primBuf, 65000)
		n = MarshalUint32(n, primBuf, 4000000000)
		n = MarshalUint64(n, primBuf, 18446744073709551615)
		n = MarshalFloat32(n, primBuf, -12.5)
		n = MarshalFloat64(n, primBuf, 12345.625)
		_ = MarshalTime(n, primBuf, tv)
	})

	assertZero("Unmarshal+SkipPrimitives", func() {
		n := 0
		var err error
		if n, _, err = UnmarshalBool(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalByte(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalInt(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalUint(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalUintptr(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalInt8(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalInt16(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalInt32(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalInt64(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalUint16(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalUint32(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalUint64(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalFloat32(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalFloat64(n, primBuf); err != nil {
			t.Fatal(err)
		}
		if n, _, err = UnmarshalTime(n, primBuf); err != nil {
			t.Fatal(err)
		}
	})

	strBuf := make([]byte, SizeString(sv))
	assertZero("Size+MarshalString", func() {
		_ = SizeString(sv)
		_ = MarshalString(0, strBuf, sv)
		_ = MarshalUnsafeString(0, strBuf, sv)
	})
	assertZero("Skip+UnmarshalUnsafeString", func() {
		if _, err := SkipString(0, strBuf); err != nil {
			t.Fatal(err)
		}
		if _, _, err := UnmarshalUnsafeString(0, strBuf); err != nil {
			t.Fatal(err)
		}
	})

	bytesBuf := make([]byte, SizeBytes(bsv))
	assertZero("Size+MarshalBytes", func() {
		_ = SizeBytes(bsv)
		_ = MarshalBytes(0, bytesBuf, bsv)
	})
	assertZero("Skip+UnmarshalBytesCropped", func() {
		if _, err := SkipBytes(0, bytesBuf); err != nil {
			t.Fatal(err)
		}
		if _, _, err := UnmarshalBytesCropped(0, bytesBuf); err != nil {
			t.Fatal(err)
		}
	})

	baBuf := make([]byte, SizeByteArray(len(fixedB)))
	var baOut [3]byte
	assertZero("Size+Marshal+UnmarshalByteArray", func() {
		_ = SizeByteArray(len(fixedB))
		MarshalByteArray(0, baBuf, fixedB[:])
		if _, err := UnmarshalByteArray(0, baBuf, baOut[:]); err != nil {
			t.Fatal(err)
		}
	})

	arrBuf := make([]byte, SizeArray(arr4[:], SizeInt32))
	var arrOut [4]int32
	var depth DecodeDepth
	assertZero("Size+Marshal+UnmarshalArrayWithDepth", func() {
		_ = SizeArray(arr4[:], SizeInt32)
		MarshalArray(0, arrBuf, arr4[:], MarshalInt32)
		InitDecodeDepth(&depth, MaxDecodeDepth)
		if _, err := UnmarshalArrayWithDepth(0, arrBuf, &depth, arrOut[:], unmarshalInt32Depth); err != nil {
			t.Fatal(err)
		}
	})

	sliceBuf := make([]byte, SizeSlice(slice4, SizeInt32))
	assertZero("Size+Marshal+SkipSlice+SkipSliceWithDepth", func() {
		_ = SizeSlice(slice4, SizeInt32)
		MarshalSlice(0, sliceBuf, slice4, MarshalInt32)
		if _, err := SkipSlice(0, sliceBuf, skipInt32Plain); err != nil {
			t.Fatal(err)
		}
		InitDecodeDepth(&depth, MaxDecodeDepth)
		if _, err := SkipSliceWithDepth(0, sliceBuf, &depth, skipInt32Depth); err != nil {
			t.Fatal(err)
		}
	})

	mapBuf := make([]byte, SizeMapFn(mp, SizeString, SizeInt32))
	assertZero("SizeMapFn+MarshalMap+SkipMap+SkipMapWithDepth", func() {
		_ = SizeMapFn(mp, SizeString, SizeInt32)
		MarshalMap(0, mapBuf, mp, MarshalString, MarshalInt32)
		if _, err := SkipMap(0, mapBuf, skipStringPlain, skipInt32Plain); err != nil {
			t.Fatal(err)
		}
		InitDecodeDepth(&depth, MaxDecodeDepth)
		if _, err := SkipMapWithDepth(0, mapBuf, &depth, skipStringDepth, skipInt32Depth); err != nil {
			t.Fatal(err)
		}
	})

	ptrBuf := make([]byte, SizePointer(&ptrV, SizeInt32))
	nilBuf := make([]byte, SizePointer(nilPtr, SizeInt32))
	assertZero("Size+Marshal+SkipPointer+SkipPointerWithDepth", func() {
		_ = SizePointer(&ptrV, SizeInt32)
		MarshalPointer(0, ptrBuf, &ptrV, MarshalInt32)
		_ = SizePointer(nilPtr, SizeInt32)
		MarshalPointer(0, nilBuf, nilPtr, MarshalInt32)
		if _, err := SkipPointer(0, ptrBuf, skipInt32Plain); err != nil {
			t.Fatal(err)
		}
		InitDecodeDepth(&depth, MaxDecodeDepth)
		if _, err := SkipPointerWithDepth(0, ptrBuf, &depth, skipInt32Depth); err != nil {
			t.Fatal(err)
		}
	})

	appBuf := make([]byte, 0, 256)
	var dstBytes = make([]byte, 0, 16)
	termBuf := make([]byte, 8)
	assertZero("Append+ReuseHelpers", func() {
		b := appBuf[:0]
		b = Grow(b, 128)
		b = AppendBool(b, true)
		b = AppendByte(b, 201)
		b = AppendInt8(b, -42)
		b = AppendInt16(b, -1234)
		b = AppendInt32(b, -123456)
		b = AppendInt64(b, -9999999999)
		b = AppendUint16(b, 65000)
		b = AppendUint32(b, 4000000000)
		b = AppendUint64(b, 18446744073709551615)
		b = AppendFloat32(b, -12.5)
		b = AppendFloat64(b, 12345.625)
		b = AppendUint(b, 300)
		b = AppendInt(b, -7)
		b = AppendUintptr(b, 9001)
		b = AppendTime(b, tv)
		b = AppendString(b, sv)
		b = AppendBytes(b, bsv)
		b = AppendByteArray(b, fixedB[:])
		_ = AppendTerminator(b)

		if _, err := UnmarshalBytesInto(0, bytesBuf, &dstBytes); err != nil {
			t.Fatal(err)
		}
		MarshalTerminator(0, termBuf)
		if _, err := CheckTerminator(0, termBuf); err != nil {
			t.Fatal(err)
		}
		if _, err := CheckSliceCount[int32](sliceBuf, 1, 4); err != nil {
			t.Fatal(err)
		}
		if _, err := CheckMapCount[string, int32](mapBuf, 1, 2); err != nil {
			t.Fatal(err)
		}
	})
}

func BenchmarkPrimitives(b *testing.B) {
	buf := make([]byte, 128)
	tv := time.Unix(123456789, 123)
	n := MarshalInt(0, buf, -7)
	n = MarshalUint64(n, buf, 18446744073709551615)
	n = MarshalFloat64(n, buf, 12345.625)
	_ = MarshalTime(n, buf, tv)

	b.Run("Size", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = SizeInt(-7) + SizeUint64(18446744073709551615) + SizeFloat64(12345.625) + SizeTime()
		}
	})
	b.Run("Marshal", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			k := MarshalInt(0, buf, -7)
			k = MarshalUint64(k, buf, 18446744073709551615)
			k = MarshalFloat64(k, buf, 12345.625)
			_ = MarshalTime(k, buf, tv)
		}
	})
	b.Run("Unmarshal", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			k, _, _ := UnmarshalInt(0, buf)
			k, _, _ = UnmarshalUint64(k, buf)
			k, _, _ = UnmarshalFloat64(k, buf)
			_, _, _ = UnmarshalTime(k, buf)
		}
	})
}

func BenchmarkArrays(b *testing.B) {
	src := [4]int32{-10, 0, 10, 20}
	var dst [4]int32
	buf := make([]byte, SizeArray(src[:], SizeInt32))
	MarshalArray(0, buf, src[:], MarshalInt32)

	fixedB := [3]byte{1, 2, 3}
	var fixedDst [3]byte
	baBuf := make([]byte, SizeByteArray(3))
	MarshalByteArray(0, baBuf, fixedB[:])

	var d DecodeDepth
	b.Run("ByteArraySize", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = SizeByteArray(3)
		}
	})
	b.Run("ByteArrayMarshal", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = MarshalByteArray(0, baBuf, fixedB[:])
		}
	})
	b.Run("ByteArrayUnmarshal", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _ = UnmarshalByteArray(0, baBuf, fixedDst[:])
		}
	})
	b.Run("SizeArray", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = SizeArray(src[:], SizeInt32)
		}
	})
	b.Run("MarshalArray", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = MarshalArray(0, buf, src[:], MarshalInt32)
		}
	})
	b.Run("UnmarshalArrayWithDepth", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InitDecodeDepth(&d, MaxDecodeDepth)
			_, _ = UnmarshalArrayWithDepth(0, buf, &d, dst[:], unmarshalInt32Depth)
		}
	})
}

func BenchmarkContainers(b *testing.B) {
	slice := []int32{1, 2, 3, 4}
	sliceBuf := make([]byte, SizeSlice(slice, SizeInt32))
	MarshalSlice(0, sliceBuf, slice, MarshalInt32)

	mp := map[string]int32{"a": 1, "b": 2}
	mapBuf := make([]byte, SizeMapFn(mp, SizeString, SizeInt32))
	MarshalMap(0, mapBuf, mp, MarshalString, MarshalInt32)

	var d DecodeDepth
	b.Run("UnmarshalSliceWithDepth", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InitDecodeDepth(&d, MaxDecodeDepth)
			_, _, _ = UnmarshalSliceWithDepth(0, sliceBuf, &d, unmarshalInt32Depth)
		}
	})
	b.Run("SizeMapFn", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = SizeMapFn(mp, SizeString, SizeInt32)
		}
	})
	b.Run("UnmarshalMapWithDepth", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InitDecodeDepth(&d, MaxDecodeDepth)
			_, _, _ = UnmarshalMapWithDepth(0, mapBuf, &d, func(n int, buf []byte, _ *DecodeDepth) (int, string, error) {
				return UnmarshalString(n, buf)
			}, unmarshalInt32Depth)
		}
	})
	b.Run("SkipSliceWithDepth", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InitDecodeDepth(&d, MaxDecodeDepth)
			_, _ = SkipSliceWithDepth(0, sliceBuf, &d, skipInt32Depth)
		}
	})
	b.Run("SkipMapWithDepth", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InitDecodeDepth(&d, MaxDecodeDepth)
			_, _ = SkipMapWithDepth(0, mapBuf, &d, skipStringDepth, skipInt32Depth)
		}
	})
}
