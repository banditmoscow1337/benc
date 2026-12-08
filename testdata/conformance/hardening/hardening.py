import bstd
from model_benc import Root

wires = {}
with open("wires.txt", "r", encoding="utf-8") as f:
    for line in f:
        line = line.strip()
        if "=" not in line:
            continue
        k, v = line.split("=", 1)
        wires[k] = bytes.fromhex(v)

valid = wires["valid"]
end, _ = Root.unmarshal_with_depth(0, valid, bstd.DecodeDepth(128))
assert end == len(valid)

try:
    Root.unmarshal_with_depth(0, valid, bstd.DecodeDepth(1))
    raise AssertionError("expected DECODE_LIMIT")
except bstd.BencException as e:
    assert e.error_type == bstd.BencError.DECODE_LIMIT

for name in ("bad_utf8", "bad_term", "dup_key", "mid_err"):
    try:
        Root.unmarshal(0, wires[name])
        raise AssertionError(f"expected BencException for {name}")
    except bstd.BencException:
        pass

for name in ("trunc_end", "trunc_fixed", "trunc_numbers"):
    try:
        Root.unmarshal(0, wires[name])
        raise AssertionError(f"expected BUF_TOO_SMALL for {name}")
    except bstd.BencException as e:
        assert e.error_type == bstd.BencError.BUF_TOO_SMALL

r1 = Root()
r1.Fixed = bytes([1, 2])
for fn in (r1.size, lambda: r1.marshal(0, bytearray(4096))):
    try:
        fn()
        raise AssertionError("expected ValueError for Fixed len")
    except ValueError:
        pass

r2 = Root()
r2.Numbers = [-2]
for fn in (r2.size, lambda: r2.marshal(0, bytearray(4096))):
    try:
        fn()
        raise AssertionError("expected ValueError for Numbers len")
    except ValueError:
        pass
