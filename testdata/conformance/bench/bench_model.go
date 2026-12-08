package benchmodels

import "time"

type Flat struct {
	Flag    bool
	I       int
	U       uint
	PtrVal  uintptr
	I8      int8
	I16     int16
	I32     int32
	I64     int64
	Count   uint8
	U16     uint16
	U32     uint32
	U64     uint64
	F32     float32
	F64     float64
	R       rune
	Fixed   [3]byte
	Numbers [2]int32
	When    time.Time
}

type Child struct {
	ID     int64
	Text   string
	Scores []uint8
}

type Labels map[string]int32

type Root struct {
	S             string
	Flag          bool
	I             int
	Fixed         [3]byte
	Numbers       [2]int32
	FixedChildren [2]Child
	Raw           []byte
	Children      []Child
	Matrix        [][]int32
	P             *Child
	OptNums       *[2]int32
	Dict          map[string]Child
	MapSlices     map[string][]int32
	Named         Labels
	When          time.Time
}
