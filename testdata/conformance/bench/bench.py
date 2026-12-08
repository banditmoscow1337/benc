import time
import tracemalloc
import bstd
from bench_model_benc import Child, Flat, Labels, Root

f = Flat(
    Flag=True, I=-7, U=300, PtrVal=9001,
    I8=-42, I16=-1234, I32=-123456, I64=(1 << 63) - 1,
    Count=201, U16=65000, U32=4000000000, U64=(1 << 64) - 1,
    F32=-12.5, F64=12345.625, R=1071,
    Fixed=bytes([1, 2, 3]), Numbers=[-2, 5],
    When=123456789000000123,
)
flat_buf = bytearray(f.size())
assert f.marshal(0, flat_buf) == len(flat_buf)

r = Root(
    S="A\0B", Flag=True, I=-7,
    Fixed=bytes([1, 2, 3]), Numbers=[-2, 5],
    FixedChildren=[
        Child(ID=11, Text="fc1", Scores=bytes([1, 2])),
        Child(ID=12, Text="fc2", Scores=bytes([3])),
    ],
    Raw=bytes([0, 255, 42]),
    Children=[Child(ID=-9, Text="x", Scores=bytes([4, 5]))],
    Matrix=[[1, -2], [3, 4]],
    P=Child(ID=3, Text="p", Scores=bytes([6])),
    OptNums=[-10, 20],
    Dict={
        "alpha": Child(ID=4, Text="z", Scores=bytes([7])),
        "beta": Child(ID=5, Text="w", Scores=bytes([8])),
    },
    MapSlices={"ms": [-3, 7]},
    Named=Labels({"n1": -5, "n2": 42}),
    When=123456789000000123,
)
root_buf = bytearray(r.size())
assert r.marshal(0, root_buf) == len(root_buf)

def measure(op, time_iters, alloc_iters, fn):
    for _ in range(500):
        fn()
    t0 = time.perf_counter_ns()
    for _ in range(time_iters):
        fn()
    t1 = time.perf_counter_ns()
    ns_per_op = (t1 - t0) / time_iters

    keep = [None] * alloc_iters
    tracemalloc.start()
    tracemalloc.clear_traces()
    for i in range(alloc_iters):
        keep[i] = fn()
    snap = tracemalloc.take_snapshot()
    tracemalloc.stop()
    total_blocks = sum(st.count for st in snap.statistics("lineno"))
    total_bytes = sum(st.size for st in snap.statistics("lineno"))
    print(f"py {op}: {ns_per_op:.2f} ns/op, {total_blocks // alloc_iters} allocs/op, {total_bytes // alloc_iters} B/op")

depth = bstd.DecodeDepth()
measure("Flat.Size", 10000, 1000, lambda: f.size())
measure("Flat.Marshal", 10000, 1000, lambda: f.marshal(0, flat_buf))
measure("Flat.UnmarshalWithDepth", 5000, 500, lambda: Flat.unmarshal_with_depth(0, flat_buf, depth)[1])
measure("Root.Size", 5000, 1000, lambda: r.size())
measure("Root.Marshal", 5000, 1000, lambda: r.marshal(0, root_buf))
measure("Root.UnmarshalWithDepth", 2000, 300, lambda: Root.unmarshal_with_depth(0, root_buf, depth)[1])
