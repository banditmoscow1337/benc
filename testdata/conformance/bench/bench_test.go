package benchmodels

import (
	"bytes"
	"fmt"
	"math"
	"testing"
	"time"

	bstd "github.com/banditmoscow1337/benc/v2/std/golang"
)

func sampleFlat() Flat {
	return Flat{
		Flag:    true,
		I:       -7,
		U:       300,
		PtrVal:  9001,
		I8:      -42,
		I16:     -1234,
		I32:     -123456,
		I64:     math.MaxInt64,
		Count:   201,
		U16:     65000,
		U32:     4000000000,
		U64:     math.MaxUint64,
		F32:     -12.5,
		F64:     12345.625,
		R:       1071,
		Fixed:   [3]byte{1, 2, 3},
		Numbers: [2]int32{-2, 5},
		When:    time.Unix(123456789, 123),
	}
}

func sampleRoot() Root {
	optNums := [2]int32{-10, 20}
	return Root{
		S:       "A\x00B",
		Flag:    true,
		I:       -7,
		Fixed:   [3]byte{1, 2, 3},
		Numbers: [2]int32{-2, 5},
		FixedChildren: [2]Child{
			{ID: 11, Text: "fc1", Scores: []uint8{1, 2}},
			{ID: 12, Text: "fc2", Scores: []uint8{3}},
		},
		Raw:       []byte{0, 255, 42},
		Children:  []Child{{ID: -9, Text: "x", Scores: []uint8{4, 5}}},
		Matrix:    [][]int32{{1, -2}, {3, 4}},
		P:         &Child{ID: 3, Text: "p", Scores: []uint8{6}},
		OptNums:   &optNums,
		Dict:      map[string]Child{"alpha": {ID: 4, Text: "z", Scores: []uint8{7}}, "beta": {ID: 5, Text: "w", Scores: []uint8{8}}},
		MapSlices: map[string][]int32{"ms": {-3, 7}},
		Named:     Labels{"n1": -5, "n2": 42},
		When:      time.Unix(123456789, 123),
	}
}

func reportBench(lang, op string, res testing.BenchmarkResult, exactAllocs float64) {
	allocs := exactAllocs
	if allocs < 0 {
		allocs = float64(res.AllocsPerOp())
	}
	fmt.Printf("%s %s: %.2f ns/op, %.0f allocs/op, %d B/op\n", lang, op, float64(res.T.Nanoseconds())/float64(res.N), allocs, res.AllocedBytesPerOp())
}

func TestBenchBudgetsGo(t *testing.T) {
	flat := sampleFlat()
	flatBuf := make([]byte, flat.Size())
	if flat.Marshal(0, flatBuf) != len(flatBuf) {
		t.Fatal("flat marshal")
	}
	if !bytes.Equal(flat.AppendMarshal(nil), flatBuf) {
		t.Fatal("flat AppendMarshal mismatch")
	}

	root := sampleRoot()
	rootBuf := make([]byte, root.Size())
	if root.Marshal(0, rootBuf) != len(rootBuf) {
		t.Fatal("root marshal")
	}
	rootApp := root.AppendMarshal(nil)
	if len(rootApp) != len(rootBuf) {
		t.Fatalf("root AppendMarshal len=%d want=%d", len(rootApp), len(rootBuf))
	}
	var rootAppOut Root
	if n, err := rootAppOut.Unmarshal(0, rootApp); err != nil || n != len(rootApp) {
		t.Fatalf("root AppendMarshal unmarshal failed: n=%d len=%d err=%v", n, len(rootApp), err)
	}
	if err := CompareRoot(root, rootAppOut); err != nil {
		t.Fatalf("root AppendMarshal CompareRoot mismatch: %v", err)
	}

	rootNoMS := sampleRoot()
	rootNoMS.MapSlices = nil
	rootNoMSBuf := rootNoMS.AppendMarshal(nil)

	var sinkInt int
	var flatOut Flat
	var depth bstd.DecodeDepth
	flatAppBuf := make([]byte, 0, len(flatBuf))
	rootAppBuf := make([]byte, 0, len(rootBuf))

	flatSizeAllocs := testing.AllocsPerRun(1000, func() { sinkInt = flat.Size() })
	flatMarshalAllocs := testing.AllocsPerRun(1000, func() { sinkInt = flat.Marshal(0, flatBuf) })
	flatAppendAllocs := testing.AllocsPerRun(1000, func() { flatAppBuf = flat.AppendMarshal(flatAppBuf[:0]) })
	flatUnmarshalAllocs := testing.AllocsPerRun(1000, func() {
		if _, err := flatOut.Unmarshal(0, flatBuf); err != nil {
			t.Fatal(err)
		}
	})
	flatUnmarshalDepthAllocs := testing.AllocsPerRun(1000, func() {
		bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)
		if _, err := flatOut.UnmarshalWithDepth(0, flatBuf, &depth); err != nil {
			t.Fatal(err)
		}
	})

	rootSizeAllocs := testing.AllocsPerRun(1000, func() { sinkInt = root.Size() })
	rootMarshalAllocs := testing.AllocsPerRun(1000, func() { sinkInt = root.Marshal(0, rootBuf) })
	rootAppendAllocs := testing.AllocsPerRun(1000, func() { rootAppBuf = root.AppendMarshal(rootAppBuf[:0]) })
	rootUnmarshalAllocs := testing.AllocsPerRun(200, func() {
		var r Root
		if _, err := r.Unmarshal(0, rootBuf); err != nil {
			t.Fatal(err)
		}
	})
	rootUnmarshalDepthAllocs := testing.AllocsPerRun(200, func() {
		var r Root
		bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)
		if _, err := r.UnmarshalWithDepth(0, rootBuf, &depth); err != nil {
			t.Fatal(err)
		}
	})
	rootZeroCopyAllocs := testing.AllocsPerRun(200, func() {
		var r Root
		if _, err := r.UnmarshalZeroCopy(0, rootBuf); err != nil {
			t.Fatal(err)
		}
	})

	var rootReuseOut Root
	if _, err := rootReuseOut.UnmarshalReuse(0, rootBuf); err != nil {
		t.Fatal(err)
	}
	rootReuseAllocs := testing.AllocsPerRun(500, func() {
		if _, err := rootReuseOut.UnmarshalReuse(0, rootBuf); err != nil {
			t.Fatal(err)
		}
	})

	var rootZCReuseOut Root
	if _, err := rootZCReuseOut.UnmarshalZeroCopyReuse(0, rootBuf); err != nil {
		t.Fatal(err)
	}
	rootZCReuseAllocs := testing.AllocsPerRun(500, func() {
		if _, err := rootZCReuseOut.UnmarshalZeroCopyReuse(0, rootBuf); err != nil {
			t.Fatal(err)
		}
	})

	var rootNoMSOut Root
	if _, err := rootNoMSOut.UnmarshalZeroCopyReuse(0, rootNoMSBuf); err != nil {
		t.Fatal(err)
	}
	rootNoMSZCReuseAllocs := testing.AllocsPerRun(500, func() {
		if _, err := rootNoMSOut.UnmarshalZeroCopyReuse(0, rootNoMSBuf); err != nil {
			t.Fatal(err)
		}
	})

	_ = sinkInt
	if flatSizeAllocs != 0 || flatMarshalAllocs != 0 || flatAppendAllocs != 0 || flatUnmarshalAllocs != 0 || flatUnmarshalDepthAllocs != 0 {
		t.Fatalf("Flat allocs: size=%.0f marshal=%.0f append=%.0f unmarshal=%.0f unmarshalDepth=%.0f",
			flatSizeAllocs, flatMarshalAllocs, flatAppendAllocs, flatUnmarshalAllocs, flatUnmarshalDepthAllocs)
	}
	if rootSizeAllocs != 0 || rootMarshalAllocs != 0 || rootAppendAllocs != 0 {
		t.Fatalf("Root Size/Marshal/Append allocs: size=%.0f marshal=%.0f append=%.0f",
			rootSizeAllocs, rootMarshalAllocs, rootAppendAllocs)
	}
	if rootUnmarshalAllocs > rootUnmarshalDepthAllocs {
		t.Fatalf("Root.Unmarshal allocs %.0f > Root.UnmarshalWithDepth %.0f", rootUnmarshalAllocs, rootUnmarshalDepthAllocs)
	}
	if rootZeroCopyAllocs > 13 {
		t.Fatalf("Root.UnmarshalZeroCopy allocs %.0f > 13", rootZeroCopyAllocs)
	}
	if rootReuseAllocs > 11 {
		t.Fatalf("Root.UnmarshalReuse allocs %.0f > 11", rootReuseAllocs)
	}
	if rootZCReuseAllocs > 1 {
		t.Fatalf("Root.UnmarshalZeroCopyReuse allocs %.0f > 1", rootZCReuseAllocs)
	}
	if rootNoMSZCReuseAllocs != 0 {
		t.Fatalf("RootNoMapSlices.UnmarshalZeroCopyReuse allocs %.0f != 0", rootNoMSZCReuseAllocs)
	}

	bBench := func(fn func(b *testing.B)) testing.BenchmarkResult {
		return testing.Benchmark(func(b *testing.B) {
			b.ReportAllocs()
			fn(b)
		})
	}
	reportBench("go", "Flat.Size", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			sinkInt = flat.Size()
		}
	}), flatSizeAllocs)
	reportBench("go", "Flat.Marshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			sinkInt = flat.Marshal(0, flatBuf)
		}
	}), flatMarshalAllocs)
	reportBench("go", "Flat.AppendMarshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			flatAppBuf = flat.AppendMarshal(flatAppBuf[:0])
		}
	}), flatAppendAllocs)
	reportBench("go", "Flat.Unmarshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = flatOut.Unmarshal(0, flatBuf)
		}
	}), flatUnmarshalAllocs)
	reportBench("go", "Flat.UnmarshalWithDepth", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)
			_, _ = flatOut.UnmarshalWithDepth(0, flatBuf, &depth)
		}
	}), flatUnmarshalDepthAllocs)
	reportBench("go", "Root.Size", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			sinkInt = root.Size()
		}
	}), rootSizeAllocs)
	reportBench("go", "Root.Marshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			sinkInt = root.Marshal(0, rootBuf)
		}
	}), rootMarshalAllocs)
	reportBench("go", "Root.AppendMarshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			rootAppBuf = root.AppendMarshal(rootAppBuf[:0])
		}
	}), rootAppendAllocs)
	reportBench("go", "Root.Unmarshal", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var r Root
			_, _ = r.Unmarshal(0, rootBuf)
		}
	}), rootUnmarshalAllocs)
	reportBench("go", "Root.UnmarshalWithDepth", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var r Root
			bstd.InitDecodeDepth(&depth, bstd.MaxDecodeDepth)
			_, _ = r.UnmarshalWithDepth(0, rootBuf, &depth)
		}
	}), rootUnmarshalDepthAllocs)
	reportBench("go", "Root.UnmarshalZeroCopy", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			var r Root
			_, _ = r.UnmarshalZeroCopy(0, rootBuf)
		}
	}), rootZeroCopyAllocs)
	reportBench("go", "Root.UnmarshalReuse", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = rootReuseOut.UnmarshalReuse(0, rootBuf)
		}
	}), rootReuseAllocs)
	reportBench("go", "Root.UnmarshalZeroCopyReuse", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = rootZCReuseOut.UnmarshalZeroCopyReuse(0, rootBuf)
		}
	}), rootZCReuseAllocs)
	reportBench("go", "RootNoMapSlices.UnmarshalZeroCopyReuse", bBench(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_, _ = rootNoMSOut.UnmarshalZeroCopyReuse(0, rootNoMSBuf)
		}
	}), rootNoMSZCReuseAllocs)
}
