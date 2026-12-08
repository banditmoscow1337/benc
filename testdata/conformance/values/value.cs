using System;
using System.Collections.Generic;
using System.Linq;

public static class BencValue {
  public static void Main() {
    var v = new Root();
    v.S = "A\0B";
    v.EmptyS = "";
    v.Flag = true;
    v.I = -7;
    v.U = 300;
    v.PtrVal = 9001;
    v.I8 = -42;
    v.I16 = -1234;
    v.I32 = -123456;
    v.I64Min = long.MinValue;
    v.I64Max = long.MaxValue;
    v.Count = 201;
    v.U16 = 65000;
    v.U32 = 4000000000;
    v.U64Max = ulong.MaxValue;
    v.F32 = -12.5f;
    v.F64 = 12345.625;
    v.R = 1071;
    v.Fixed = new byte[] {1, 2, 3};
    v.Numbers = new List<int> {-2, 5};
    v.FixedChildren = new List<Child> {
      new Child { ID = 11, Text = "fc1", Scores = new byte[] {1, 2} },
      new Child { ID = 12, Text = "fc2", Scores = Array.Empty<byte>() }
    };
    v.Raw = new byte[] {0, 255};
    v.EmptyRaw = Array.Empty<byte>();
    v.Children = new List<Child> { new Child { ID = -9, Text = "x", Scores = new byte[] {4, 5} } };
    v.EmptyChildren = new List<Child>();
    v.Groups = new List<byte[]> { new byte[] {0, 1} };
    v.Matrix = new List<List<int>> { new List<int> {1, -2}, new List<int>(), new List<int> {3} };
    v.P = new Child { ID = 3, Text = "p", Scores = new byte[] {6} };
    v.NilP = null;
    v.OptNums = new List<int> {-10, 20};
    v.Dict["d"] = new Child { ID = 4, Text = "z", Scores = new byte[] {7} };
    v.EmptyDict = new Dictionary<string, Child>();
    v.MapSlices["ms"] = new List<int> {-3, 7};
    v.PtrMap[ulong.MaxValue] = new Child { ID = 8, Text = "pm", Scores = new byte[] {9} };
    v.Named.Value["n"] = -5;
    v.When = 123456789000000123;
    v.NegWhen = -1;

    var wire = new byte[v.Size()];
    Span<byte> writer = wire;
    v.Marshal(ref writer);
    if (!writer.IsEmpty) throw new Exception("size mismatch");

    ReadOnlySpan<byte> reader = wire;
    var copy = Root.Unmarshal(ref reader);
    if (!reader.IsEmpty) throw new Exception("decode mismatch");
    if (copy.S != v.S || copy.EmptyS.Length != 0 || !copy.Flag) throw new Exception("string/bool mismatch");
    if (copy.I64Min != long.MinValue || copy.I64Max != long.MaxValue || copy.U64Max != ulong.MaxValue) throw new Exception("64-bit extreme mismatch");
    if (copy.When != v.When || copy.NegWhen != -1) throw new Exception("time mismatch");
    if (copy.NilP != null || copy.OptNums == null || !copy.OptNums.SequenceEqual(v.OptNums)) throw new Exception("pointer mismatch");
    if (copy.PtrMap[ulong.MaxValue]?.ID != 8) throw new Exception("ptrmap mismatch");

    var again = new byte[copy.Size()];
    Span<byte> second = again;
    copy.Marshal(ref second);
    if (!second.IsEmpty || !wire.AsSpan().SequenceEqual(again)) throw new Exception("roundtrip mismatch");

    Console.WriteLine("WIRE=" + Convert.ToHexString(wire).ToLowerInvariant());
  }
}
