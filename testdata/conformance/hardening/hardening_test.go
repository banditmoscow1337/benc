package models

import (
	"bytes"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	bstd "github.com/banditmoscow1337/benc/v2/std/golang"
)

func loadHardeningWires(t *testing.T) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile("wires.txt")
	if err != nil {
		t.Fatalf("read wires.txt: %v", err)
	}
	res := make(map[string][]byte)
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("bad wire line: %q", line)
		}
		b, err := hex.DecodeString(strings.TrimSpace(v))
		if err != nil {
			t.Fatalf("decode %s hex: %v", k, err)
		}
		res[strings.TrimSpace(k)] = b
	}
	return res
}

func TestGeneratedHardeningGo(t *testing.T) {
	wires := loadHardeningWires(t)
	valid := wires["valid"]

	var baseline Root
	if n, err := baseline.Unmarshal(0, valid); err != nil || n != len(valid) {
		t.Fatalf("baseline Unmarshal failed: n=%d err=%v", n, err)
	}
	appended := baseline.AppendMarshal(nil)
	if !bytes.Equal(appended, valid) {
		t.Fatalf("AppendMarshal mismatch: len=%d want=%d", len(appended), len(valid))
	}
	reusedBuf := make([]byte, 0, len(valid))
	reusedBuf = baseline.AppendMarshal(reusedBuf)
	if !bytes.Equal(reusedBuf, valid) {
		t.Fatalf("AppendMarshal(prealloc) mismatch")
	}

	modes := []struct {
		name      string
		decode    func(*Root, int, []byte) (int, error)
		withDepth func(*Root, int, []byte, *bstd.DecodeDepth) (int, error)
	}{
		{"Unmarshal", (*Root).Unmarshal, (*Root).UnmarshalWithDepth},
		{"UnmarshalZeroCopy", (*Root).UnmarshalZeroCopy, (*Root).UnmarshalZeroCopyWithDepth},
		{"UnmarshalReuse", (*Root).UnmarshalReuse, (*Root).UnmarshalReuseWithDepth},
		{"UnmarshalZeroCopyReuse", (*Root).UnmarshalZeroCopyReuse, (*Root).UnmarshalZeroCopyReuseWithDepth},
	}

	emptyRoot := Root{When: time.Unix(0, 0), NegWhen: time.Unix(0, 0)}
	emptyWire := emptyRoot.AppendMarshal(nil)

	for _, m := range modes {
		var d128 bstd.DecodeDepth
		bstd.InitDecodeDepth(&d128, 128)
		var out Root
		n, err := m.withDepth(&out, 0, valid, &d128)
		if err != nil || n != len(valid) {
			t.Fatalf("%sWithDepth(128) failed: n=%d len=%d err=%v", m.name, n, len(valid), err)
		}
		if err := CompareRoot(baseline, out); err != nil {
			t.Fatalf("%s CompareRoot(valid) mismatch: %v", m.name, err)
		}

		// Transition shape on same receiver: populated -> empty -> populated.
		bstd.InitDecodeDepth(&d128, 128)
		if n, err := m.withDepth(&out, 0, emptyWire, &d128); err != nil || n != len(emptyWire) {
			t.Fatalf("%sWithDepth(empty) failed: n=%d err=%v", m.name, n, err)
		}
		if err := CompareRoot(emptyRoot, out); err != nil {
			t.Fatalf("%s CompareRoot(empty) mismatch: %v", m.name, err)
		}
		if n, err := m.decode(&out, 0, valid); err != nil || n != len(valid) {
			t.Fatalf("%s(re-populated) failed: n=%d err=%v", m.name, n, err)
		}
		if err := CompareRoot(baseline, out); err != nil {
			t.Fatalf("%s CompareRoot(re-populated) mismatch: %v", m.name, err)
		}

		var d1 bstd.DecodeDepth
		bstd.InitDecodeDepth(&d1, 1)
		var outD1 Root
		n, err = m.withDepth(&outD1, 0, valid, &d1)
		if n != 0 || !errors.Is(err, bstd.ErrDecodeLimit) {
			t.Fatalf("%s DecodeDepth(1) got n=%d err=%v, want n=0 ErrDecodeLimit", m.name, n, err)
		}

		var outNil Root
		n, err = m.withDepth(&outNil, 0, valid, nil)
		if n != 0 || !errors.Is(err, bstd.ErrDecodeLimit) {
			t.Fatalf("%s nil DecodeDepth got n=%d err=%v, want n=0 ErrDecodeLimit", m.name, n, err)
		}

		for _, name := range []string{"bad_utf8", "bad_term", "trunc_end", "trunc_fixed", "trunc_numbers", "dup_key", "mid_err"} {
			wire := wires[name]
			var r1, r2 Root
			if n1, err1 := m.decode(&r1, 0, wire); n1 != 0 || err1 == nil {
				t.Fatalf("%s %s got n=%d err=%v, want n=0 error", name, m.name, n1, err1)
			}
			var dd bstd.DecodeDepth
			bstd.InitDecodeDepth(&dd, 128)
			if n2, err2 := m.withDepth(&r2, 0, wire, &dd); n2 != 0 || err2 == nil {
				t.Fatalf("%s %sWithDepth got n=%d err=%v, want n=0 error", name, m.name, n2, err2)
			}
		}

		for _, name := range []string{"mid_err", "trunc_end"} {
			padded := append(bytes.Repeat([]byte{0xAA}, 5), wires[name]...)
			var r Root
			if n, err := m.decode(&r, 5, padded); n != 0 || err == nil {
				t.Fatalf("%s padded %s(5) got n=%d err=%v, want n=0 error", name, m.name, n, err)
			}
		}
	}
}
