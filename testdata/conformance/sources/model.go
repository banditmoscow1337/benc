package models

import "time"

type Root struct {
	S             string
	EmptyS        string
	Flag          bool
	I             int
	U             uint
	PtrVal        uintptr
	I8            int8
	I16           int16
	I32           int32
	I64Min        int64
	I64Max        int64
	Count         uint8
	U16           uint16
	U32           uint32
	U64Max        uint64
	F32           float32
	F64           float64
	R             rune
	Fixed         [3]byte
	Numbers       [2]int32
	FixedChildren [2]Child
	Raw           []byte
	EmptyRaw      []byte
	Children      []Child
	EmptyChildren []Child
	Groups        [][]byte
	Matrix        [][]int32
	P             *Child
	NilP          *Child
	OptNums       *[2]int32
	Dict          map[string]Child
	EmptyDict     map[string]Child
	MapSlices     map[string][]int32
	PtrMap        map[uint64]*Child
	Named         Labels
	When          time.Time
	NegWhen       time.Time
}

type Labels map[string]int32

type Child struct {
	ID     int64
	Text   string
	Scores []uint8
}
