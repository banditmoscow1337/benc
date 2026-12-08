#[path = "../bench_model_benc.rs"]
mod model;

use std::alloc::{GlobalAlloc, Layout, System};
use std::hint::black_box;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::time::Instant;

use model::{Child, Flat, Labels, Root};

struct CountingAlloc;

static TRACK: AtomicBool = AtomicBool::new(false);
static ALLOC_CALLS: AtomicUsize = AtomicUsize::new(0);
static FREE_CALLS: AtomicUsize = AtomicUsize::new(0);
static ALLOC_BYTES: AtomicUsize = AtomicUsize::new(0);

unsafe impl GlobalAlloc for CountingAlloc {
    unsafe fn alloc(&self, layout: Layout) -> *mut u8 {
        if TRACK.load(Ordering::Relaxed) {
            ALLOC_CALLS.fetch_add(1, Ordering::Relaxed);
            ALLOC_BYTES.fetch_add(layout.size(), Ordering::Relaxed);
        }
        unsafe { System.alloc(layout) }
    }
    unsafe fn dealloc(&self, ptr: *mut u8, layout: Layout) {
        if TRACK.load(Ordering::Relaxed) {
            FREE_CALLS.fetch_add(1, Ordering::Relaxed);
        }
        unsafe { System.dealloc(ptr, layout) }
    }
}

#[global_allocator]
static ALLOC: CountingAlloc = CountingAlloc;

fn reset() {
    ALLOC_CALLS.store(0, Ordering::SeqCst);
    FREE_CALLS.store(0, Ordering::SeqCst);
    ALLOC_BYTES.store(0, Ordering::SeqCst);
}

fn measure<F: FnMut()>(op: &str, iters: usize, expect_zero: bool, check_balanced: bool, mut f: F) {
    reset();
    TRACK.store(true, Ordering::SeqCst);
    let t0 = Instant::now();
    for _ in 0..iters {
        f();
    }
    let dt = t0.elapsed();
    TRACK.store(false, Ordering::SeqCst);
    let calls = ALLOC_CALLS.load(Ordering::SeqCst);
    let frees = FREE_CALLS.load(Ordering::SeqCst);
    let bytes = ALLOC_BYTES.load(Ordering::SeqCst);
    if expect_zero {
        assert_eq!(calls, 0, "{op} allocated {calls} times ({bytes} B)");
    }
    if check_balanced {
        assert_eq!(calls, frees, "{op} leak: allocs={calls} frees={frees}");
    }
    let ns = dt.as_nanos() as f64 / iters as f64;
    println!("rs {op}: {ns:.2} ns/op, {} allocs/op, {} B/op", calls / iters, bytes / iters);
}

fn main() {
    let f = Flat {
        Flag: true,
        I: -7,
        U: 300,
        PtrVal: 9001,
        I8: -42,
        I16: -1234,
        I32: -123456,
        I64: i64::MAX,
        Count: 201,
        U16: 65000,
        U32: 4_000_000_000,
        U64: u64::MAX,
        F32: -12.5,
        F64: 12345.625,
        R: 1071,
        Fixed: [1, 2, 3],
        Numbers: [-2, 5],
        When: chrono::DateTime::from_timestamp_nanos(123456789000000123),
    };
    let mut flat_buf = vec![0u8; f.size()];
    {
        let mut w = flat_buf.as_mut_slice();
        f.marshal(&mut w).unwrap();
    }

    let mut r = Root::default();
    r.S = "A\0B".into();
    r.Flag = true;
    r.I = -7;
    r.Fixed = [1, 2, 3];
    r.Numbers = [-2, 5];
    r.FixedChildren = [
        Child { ID: 11, Text: "fc1".into(), Scores: vec![1, 2] },
        Child { ID: 12, Text: "fc2".into(), Scores: vec![3] },
    ];
    r.Raw = vec![0, 255, 42];
    r.Children = vec![Child { ID: -9, Text: "x".into(), Scores: vec![4, 5] }];
    r.Matrix = vec![vec![1, -2], vec![3, 4]];
    r.P = Some(Child { ID: 3, Text: "p".into(), Scores: vec![6] });
    r.OptNums = Some([-10, 20]);
    r.Dict.insert("alpha".into(), Child { ID: 4, Text: "z".into(), Scores: vec![7] });
    r.Dict.insert("beta".into(), Child { ID: 5, Text: "w".into(), Scores: vec![8] });
    r.MapSlices.insert("ms".into(), vec![-3, 7]);
    r.Named = Labels(Default::default());
    r.Named.0.insert("n1".into(), -5);
    r.Named.0.insert("n2".into(), 42);
    r.When = chrono::DateTime::from_timestamp_nanos(123456789000000123);

    let mut root_buf = vec![0u8; r.size()];
    {
        let mut w = root_buf.as_mut_slice();
        r.marshal(&mut w).unwrap();
    }

    let mut depth = benc::DecodeDepth::default();
    measure("Flat.Size", 50_000, true, false, || { black_box(black_box(&f).size()); });
    measure("Flat.Marshal", 50_000, true, false, || {
        let mut w = flat_buf.as_mut_slice();
        black_box(&f).marshal(&mut w).unwrap();
        black_box(w.len());
    });
    measure("Flat.Unmarshal", 50_000, true, false, || {
        let mut rd = flat_buf.as_slice();
        black_box(Flat::unmarshal(&mut rd).unwrap());
    });
    measure("Flat.UnmarshalWithDepth", 50_000, true, false, || {
        let mut rd = flat_buf.as_slice();
        depth = benc::DecodeDepth::default();
        black_box(Flat::unmarshal_with_depth(&mut rd, &mut depth).unwrap());
    });
    measure("Root.Size", 50_000, true, false, || { black_box(black_box(&r).size()); });
    measure("Root.Marshal", 50_000, true, false, || {
        let mut w = root_buf.as_mut_slice();
        black_box(&r).marshal(&mut w).unwrap();
        black_box(w.len());
    });
    measure("Root.UnmarshalWithDepth", 5_000, false, true, || {
        let mut rd = root_buf.as_slice();
        depth = benc::DecodeDepth::default();
        black_box(Root::unmarshal_with_depth(&mut rd, &mut depth).unwrap());
    });
}
