using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Globalization;
using Bstd;

public static class BencBench {
  static long Measure(string op, int iters, Action body, long maxBytes = long.MaxValue) {
    for (int i = 0; i < 2000; i++) body();
    long b0 = GC.GetAllocatedBytesForCurrentThread();
    var sw = Stopwatch.StartNew();
    for (int i = 0; i < iters; i++) body();
    sw.Stop();
    long b1 = GC.GetAllocatedBytesForCurrentThread();
    long bytesPerOp = Math.Max(0, (b1 - b0) / iters);
    double nsPerOp = sw.Elapsed.TotalNanoseconds / iters;
    long allocsPerOp = bytesPerOp == 0 ? 0 : -1;
    if (bytesPerOp > maxBytes) {
      throw new Exception($"{op} allocated {bytesPerOp} B/op > budget {maxBytes}");
    }
    Console.WriteLine(string.Create(CultureInfo.InvariantCulture, $"cs {op}: {nsPerOp:F2} ns/op, {allocsPerOp} allocs/op, {bytesPerOp} B/op"));
    return bytesPerOp;
  }

  public static void Main() {
    var f = new Flat {
      Flag = true, I = -7, U = 300, PtrVal = 9001,
      I8 = -42, I16 = -1234, I32 = -123456, I64 = long.MaxValue,
      Count = 201, U16 = 65000, U32 = 4000000000, U64 = ulong.MaxValue,
      F32 = -12.5f, F64 = 12345.625, R = 1071,
      Fixed = new byte[] { 1, 2, 3 }, Numbers = new List<int> { -2, 5 },
      When = 123456789000000123
    };
    var flatBuf = new byte[f.Size()];
    { Span<byte> w = flatBuf; f.Marshal(ref w); }

    var r = new Root();
    r.S = "A\0B"; r.Flag = true; r.I = -7;
    r.Fixed = new byte[] { 1, 2, 3 }; r.Numbers = new List<int> { -2, 5 };
    r.FixedChildren = new List<Child> {
      new Child { ID = 11, Text = "fc1", Scores = new byte[] { 1, 2 } },
      new Child { ID = 12, Text = "fc2", Scores = new byte[] { 3 } }
    };
    r.Raw = new byte[] { 0, 255, 42 };
    r.Children = new List<Child> { new Child { ID = -9, Text = "x", Scores = new byte[] { 4, 5 } } };
    r.Matrix = new List<List<int>> { new List<int> { 1, -2 }, new List<int> { 3, 4 } };
    r.P = new Child { ID = 3, Text = "p", Scores = new byte[] { 6 } };
    r.OptNums = new List<int> { -10, 20 };
    r.Dict["alpha"] = new Child { ID = 4, Text = "z", Scores = new byte[] { 7 } };
    r.Dict["beta"] = new Child { ID = 5, Text = "w", Scores = new byte[] { 8 } };
    r.MapSlices["ms"] = new List<int> { -3, 7 };
    r.Named.Value["n1"] = -5; r.Named.Value["n2"] = 42;
    r.When = 123456789000000123;
    var rootBuf = new byte[r.Size()];
    { Span<byte> w = rootBuf; r.Marshal(ref w); }

    long sink = 0;
    var depth = new DecodeDepth();
    Measure("Flat.Size", 50000, () => { sink += f.Size(); }, 0);
    Measure("Flat.Marshal", 50000, () => { Span<byte> w = flatBuf; f.Marshal(ref w); sink += w.Length; }, 0);
    Measure("Flat.Unmarshal", 10000, () => { ReadOnlySpan<byte> rd = flatBuf; var v = Flat.Unmarshal(ref rd); sink += v.I64; }, 640);
    Measure("Flat.UnmarshalWithDepth", 10000, () => { ReadOnlySpan<byte> rd = flatBuf; var v = Flat.UnmarshalWithDepth(ref rd, depth); sink += v.I64; }, 640);
    Measure("Root.Size", 20000, () => { sink += r.Size(); });
    Measure("Root.Marshal", 20000, () => { Span<byte> w = rootBuf; r.Marshal(ref w); sink += w.Length; });
    Measure("Root.UnmarshalWithDepth", 5000, () => { ReadOnlySpan<byte> rd = rootBuf; var v = Root.UnmarshalWithDepth(ref rd, depth); sink += v.Dict.Count; });
    if (sink == long.MinValue) Console.WriteLine(sink);
  }
}
