package models

import (
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func crossRoot() Root {
	optNums := [2]int32{-10, 20}
	return Root{
		S:      "A\x00B",
		EmptyS: "",
		Flag:   true,
		I:      -7,
		U:      300,
		PtrVal: 9001,
		I8:     -42,
		I16:    -1234,
		I32:    -123456,
		I64Min: math.MinInt64,
		I64Max: math.MaxInt64,
		Count:  201,
		U16:    65000,
		U32:    4000000000,
		U64Max: math.MaxUint64,
		F32:    -12.5,
		F64:    12345.625,
		R:      1071,
		Fixed:  [3]byte{1, 2, 3},
		Numbers: [2]int32{-2, 5},
		FixedChildren: [2]Child{
			{ID: 11, Text: "fc1", Scores: []uint8{1, 2}},
			{ID: 12, Text: "fc2", Scores: []uint8{}},
		},
		Raw:           []byte{0, 255},
		EmptyRaw:      []byte{},
		Children:      []Child{{ID: -9, Text: "x", Scores: []uint8{4, 5}}},
		EmptyChildren: []Child{},
		Groups:        [][]byte{{0, 1}},
		Matrix:        [][]int32{{1, -2}, {}, {3}},
		P:             &Child{ID: 3, Text: "p", Scores: []uint8{6}},
		NilP:          nil,
		OptNums:       &optNums,
		Dict: map[string]Child{
			"alpha": {ID: 101, Text: "a\x001", Scores: []uint8{1, 2}},
			"beta":  {ID: -202, Text: "", Scores: []uint8{}},
			"gamma": {ID: 303, Text: "привет", Scores: []uint8{255}},
		},
		EmptyDict: map[string]Child{},
		MapSlices: map[string][]int32{
			"k1": {-3, 0, 7},
			"k2": {},
		},
		PtrMap: map[uint64]*Child{
			0:               nil,
			math.MaxUint64:  {ID: 8, Text: "pm", Scores: []uint8{9}},
		},
		Named:   Labels{"n1": -5, "n2": 42},
		When:    time.Unix(123456789, 123),
		NegWhen: time.Unix(-1, 999999999),
	}
}

func TestCross(t *testing.T) {
	want := crossRoot()
	switch os.Getenv("BENC_CROSS_MODE") {
	case "encode":
		b := make([]byte, want.Size())
		if n := want.Marshal(0, b); n != len(b) {
			t.Fatalf("marshal %d != %d", n, len(b))
		}
		fmt.Printf("WIRE=%s\n", hex.EncodeToString(b))
	case "decode":
		raw, err := os.ReadFile("wires.txt")
		if err != nil {
			t.Fatalf("read wires.txt: %v", err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			producer, hexStr, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			b, err := hex.DecodeString(strings.TrimSpace(hexStr))
			if err != nil {
				t.Fatalf("producer %s hex: %v", producer, err)
			}
			var got Root
			n, err := got.Unmarshal(0, b)
			if err != nil || n != len(b) {
				t.Fatalf("producer %s decode: n=%d len=%d err=%v", producer, n, len(b), err)
			}
			if err := CompareRoot(want, got); err != nil {
				t.Fatalf("producer %s CompareRoot mismatch: %v", producer, err)
			}
			if !got.When.Equal(want.When) || !got.NegWhen.Equal(want.NegWhen) || got.NegWhen.UnixNano() != -1 {
				t.Fatalf("producer %s time mismatch: When=%v NegWhen=%v", producer, got.When, got.NegWhen)
			}
		}
	default:
		t.Fatalf("unknown BENC_CROSS_MODE %q", os.Getenv("BENC_CROSS_MODE"))
	}
}
