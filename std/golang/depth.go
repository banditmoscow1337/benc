package bstd

import "unsafe"

// MaxDecodeDepth is the recommended nesting budget for the state-aware APIs.
const MaxDecodeDepth = 128

// DecodeDepth is a per-operation recursion budget. Pass the same value through
// every nested state-aware callback; it is not safe to share across goroutines.
// The original callback API remains available for compatibility and cannot
// automatically carry a depth budget across callbacks.
type DecodeDepth struct {
	maxDepth int
	depth    int
}

// NewDecodeDepth allocates a DecodeDepth budget permitting up to maxDepth nested
// composite calls. Panics if maxDepth <= 0.
func NewDecodeDepth(maxDepth int) *DecodeDepth {
	if maxDepth <= 0 {
		panic("benc: decode depth must be positive")
	}
	return &DecodeDepth{maxDepth: maxDepth}
}

// InitDecodeDepth initializes or resets a caller-owned DecodeDepth value (typically
// stack-allocated to avoid heap allocation) with budget maxDepth. Panics if d is nil
// or maxDepth <= 0.
func InitDecodeDepth(d *DecodeDepth, maxDepth int) {
	if d == nil {
		panic("benc: nil decode depth")
	}
	if maxDepth <= 0 {
		panic("benc: decode depth must be positive")
	}
	d.maxDepth = maxDepth
	d.depth = 0
}

// Enter increments the active recursion depth and returns ErrDecodeLimit on exhaustion.
func (d *DecodeDepth) Enter() error {
	if d == nil || d.depth >= d.maxDepth {
		return ErrDecodeLimit
	}
	d.depth++
	return nil
}

// Leave decrements the active recursion depth.
func (d *DecodeDepth) Leave() {
	if d != nil && d.depth > 0 {
		d.depth--
	}
}

func (d *DecodeDepth) enter() error { return d.Enter() }

func (d *DecodeDepth) leave() { d.Leave() }

// SkipSliceWithDepth skips a length-prefixed slice while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func SkipSliceWithDepth(n int, b []byte, d *DecodeDepth, skip func(int, []byte, *DecodeDepth) (int, error)) (int, error) {
	if skip == nil {
		panic("benc: nil slice skipper")
	}
	if err := d.enter(); err != nil {
		return 0, err
	}
	n, elementCount, err := UnmarshalUint(n, b)
	if err != nil {
		d.leave()
		return 0, err
	}
	if _, err = collectionCount(b, n, elementCount, 1, 0); err != nil {
		d.leave()
		return 0, err
	}
	for i := uint(0); i < elementCount; i++ {
		prev := n
		n, err = skip(n, b, d)
		if err != nil {
			d.leave()
			return 0, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, ErrVerifyUnmarshal
		}
	}
	n, err = checkTerminator(n, b)
	d.leave()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// SkipMapWithDepth skips a length-prefixed map while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func SkipMapWithDepth(n int, b []byte, d *DecodeDepth, key, value func(int, []byte, *DecodeDepth) (int, error)) (int, error) {
	if key == nil || value == nil {
		panic("benc: nil map skipper")
	}
	if err := d.enter(); err != nil {
		return 0, err
	}
	n, pairCount, err := UnmarshalUint(n, b)
	if err != nil {
		d.leave()
		return 0, err
	}
	if _, err = collectionCount(b, n, pairCount, 2, 0); err != nil {
		d.leave()
		return 0, err
	}
	for i := uint(0); i < pairCount; i++ {
		prev := n
		n, err = key(n, b, d)
		if err != nil {
			d.leave()
			return 0, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, ErrVerifyUnmarshal
		}
		prev = n
		n, err = value(n, b, d)
		if err != nil {
			d.leave()
			return 0, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, ErrVerifyUnmarshal
		}
	}
	n, err = checkTerminator(n, b)
	d.leave()
	if err != nil {
		return 0, err
	}
	return n, nil
}

// SkipPointerWithDepth skips a nullable pointer field while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func SkipPointerWithDepth(n int, b []byte, d *DecodeDepth, skip func(int, []byte, *DecodeDepth) (int, error)) (int, error) {
	if err := d.enter(); err != nil {
		return 0, err
	}
	n, hasValue, err := UnmarshalBool(n, b)
	if err != nil {
		d.leave()
		return 0, err
	}
	if hasValue {
		if skip == nil {
			d.leave()
			panic("benc: nil pointer skipper")
		}
		prev := n
		n, err = skip(n, b, d)
		if err != nil {
			d.leave()
			return 0, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, ErrVerifyUnmarshal
		}
	}
	d.leave()
	return n, nil
}

// UnmarshalSliceWithDepth decodes a length-prefixed slice while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func UnmarshalSliceWithDepth[T any](n int, b []byte, d *DecodeDepth, decode func(int, []byte, *DecodeDepth) (int, T, error)) (int, []T, error) {
	if decode == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalSliceWithDepth`")
	}
	if err := d.enter(); err != nil {
		return 0, nil, err
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	var t T
	s, err := collectionCount(b, n, us, 1, unsafe.Sizeof(t))
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		d.leave()
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make([]T, s)
	for i := 0; i < s; i++ {
		prev := n
		n, t, err = decode(n, b, d)
		if err != nil {
			d.leave()
			return 0, nil, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, nil, ErrVerifyUnmarshal
		}
		ts[i] = t
	}
	n, err = checkTerminator(n, b)
	d.leave()
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalMapWithDepth decodes a wire-v1 map while tracking recursion depth in d and
// rejecting duplicate decoded keys. Returns 0 and ErrDecodeLimit if d is nil or exhausted.
func UnmarshalMapWithDepth[K comparable, V any](n int, b []byte, d *DecodeDepth,
	key func(int, []byte, *DecodeDepth) (int, K, error), value func(int, []byte, *DecodeDepth) (int, V, error)) (int, map[K]V, error) {
	if key == nil || value == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalMapWithDepth`")
	}
	if err := d.enter(); err != nil {
		return 0, nil, err
	}
	n, us, err := UnmarshalUint(n, b)
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	var k K
	var v V
	s, err := collectionCount(b, n, us, 2, unsafe.Sizeof(k)+unsafe.Sizeof(v)+16)
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	if s == 0 {
		n, err = checkTerminator(n, b)
		d.leave()
		if err != nil {
			return 0, nil, err
		}
		return n, nil, nil
	}
	ts := make(map[K]V, s)
	for range s {
		beforeKey := n
		n, k, err = key(n, b, d)
		if err != nil {
			d.leave()
			return 0, nil, err
		}
		if !validProgress(beforeKey, n, b) {
			d.leave()
			return 0, nil, ErrVerifyUnmarshal
		}
		beforeValue := n
		n, v, err = value(n, b, d)
		if err != nil {
			d.leave()
			return 0, nil, err
		}
		if !validProgress(beforeValue, n, b) {
			d.leave()
			return 0, nil, ErrVerifyUnmarshal
		}
		if _, exists := ts[k]; exists {
			d.leave()
			return 0, nil, ErrDuplicateKey
		}
		ts[k] = v
	}
	n, err = checkTerminator(n, b)
	d.leave()
	if err != nil {
		return 0, nil, err
	}
	return n, ts, nil
}

// UnmarshalPointerWithDepth decodes a nullable pointer field while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func UnmarshalPointerWithDepth[T any](n int, b []byte, d *DecodeDepth, decode func(int, []byte, *DecodeDepth) (int, T, error)) (int, *T, error) {
	if decode == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalPointerWithDepth`")
	}
	if err := d.enter(); err != nil {
		return 0, nil, err
	}
	n, hasValue, err := UnmarshalBool(n, b)
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	if !hasValue {
		d.leave()
		return n, nil, nil
	}
	var t T
	prev := n
	n, t, err = decode(n, b, d)
	if err != nil {
		d.leave()
		return 0, nil, err
	}
	if !validProgress(prev, n, b) {
		d.leave()
		return 0, nil, ErrVerifyUnmarshal
	}
	d.leave()
	return n, &t, nil
}

// UnmarshalArrayWithDepth decodes a fixed-size array into dst while tracking recursion depth in d.
// Returns 0 and ErrDecodeLimit if d is nil or exhausted; errors release any depth entered.
func UnmarshalArrayWithDepth[T any](n int, b []byte, d *DecodeDepth, dst []T, decode func(int, []byte, *DecodeDepth) (int, T, error)) (int, error) {
	if decode == nil {
		panic("benc: nil unmarshaler provided in `UnmarshalArrayWithDepth`")
	}
	if err := d.enter(); err != nil {
		return 0, err
	}
	if !hasBytes(b, n, 0) {
		d.leave()
		return 0, ErrBufTooSmall
	}
	var err error
	for i := range dst {
		prev := n
		n, dst[i], err = decode(n, b, d)
		if err != nil {
			d.leave()
			return 0, err
		}
		if !validProgress(prev, n, b) {
			d.leave()
			return 0, ErrVerifyUnmarshal
		}
	}
	d.leave()
	return n, nil
}
