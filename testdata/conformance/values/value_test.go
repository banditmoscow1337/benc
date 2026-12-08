package models

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func TestWireValue(t *testing.T) {
	optNums := [2]int32{-10, 20}
	v := Root{
		S:             "A\x00B",
		EmptyS:        "",
		Flag:          true,
		I:             -7,
		U:             300,
		PtrVal:        9001,
		I8:            -42,
		I16:           -1234,
		I32:           -123456,
		I64Min:        math.MinInt64,
		I64Max:        math.MaxInt64,
		Count:         201,
		U16:           65000,
		U32:           4000000000,
		U64Max:        math.MaxUint64,
		F32:           -12.5,
		F64:           12345.625,
		R:             1071,
		Fixed:         [3]byte{1, 2, 3},
		Numbers:       [2]int32{-2, 5},
		FixedChildren: [2]Child{{ID: 11, Text: "fc1", Scores: []uint8{1, 2}}, {ID: 12, Text: "fc2", Scores: []uint8{}}},
		Raw:           []byte{0, 255},
		EmptyRaw:      []byte{},
		Children:      []Child{{ID: -9, Text: "x", Scores: []uint8{4, 5}}},
		EmptyChildren: []Child{},
		Groups:        [][]byte{{0, 1}},
		Matrix:        [][]int32{{1, -2}, {}, {3}},
		P:             &Child{ID: 3, Text: "p", Scores: []uint8{6}},
		NilP:          nil,
		OptNums:       &optNums,
		Dict:          map[string]Child{"d": {ID: 4, Text: "z", Scores: []uint8{7}}},
		EmptyDict:     map[string]Child{},
		MapSlices:     map[string][]int32{"ms": {-3, 7}},
		PtrMap:        map[uint64]*Child{math.MaxUint64: {ID: 8, Text: "pm", Scores: []uint8{9}}},
		Named:         Labels{"n": -5},
		When:          time.Unix(123456789, 123),
		NegWhen:       time.Unix(-1, 999999999),
	}
	b := make([]byte, v.Size())
	if n := v.Marshal(0, b); n != len(b) {
		t.Fatal(n, len(b))
	}
	var copyRoot Root
	read, err := copyRoot.Unmarshal(0, b)
	if err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if read != len(b) {
		t.Fatalf("Unmarshal read %d, want %d", read, len(b))
	}
	if err := CompareRoot(v, copyRoot); err != nil {
		t.Fatalf("CompareRoot mismatch: %v", err)
	}
	fmt.Printf("WIRE=%x\n", b)
}
