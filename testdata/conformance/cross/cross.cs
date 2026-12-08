using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;

public static class BencCross {
  static Child MkChild(long id, string text, params byte[] scores) =>
      new Child { ID = id, Text = text, Scores = scores };

  static Root MakeRoot() {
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
    v.Fixed = new byte[] { 1, 2, 3 };
    v.Numbers = new List<int> { -2, 5 };
    v.FixedChildren = new List<Child> { MkChild(11, "fc1", 1, 2), MkChild(12, "fc2") };
    v.Raw = new byte[] { 0, 255 };
    v.EmptyRaw = Array.Empty<byte>();
    v.Children = new List<Child> { MkChild(-9, "x", 4, 5) };
    v.EmptyChildren = new List<Child>();
    v.Groups = new List<byte[]> { new byte[] { 0, 1 } };
    v.Matrix = new List<List<int>> { new List<int> { 1, -2 }, new List<int>(), new List<int> { 3 } };
    v.P = MkChild(3, "p", 6);
    v.NilP = null;
    v.OptNums = new List<int> { -10, 20 };
    v.Dict["alpha"] = MkChild(101, "a\0" + "1", 1, 2);
    v.Dict["beta"] = MkChild(-202, "");
    v.Dict["gamma"] = MkChild(303, "\u043f\u0440\u0438\u0432\u0435\u0442", 255);
    v.EmptyDict = new Dictionary<string, Child>();
    v.MapSlices["k1"] = new List<int> { -3, 0, 7 };
    v.MapSlices["k2"] = new List<int>();
    v.PtrMap[0] = null;
    v.PtrMap[ulong.MaxValue] = MkChild(8, "pm", 9);
    v.Named.Value["n1"] = -5;
    v.Named.Value["n2"] = 42;
    v.When = 123456789000000123;
    v.NegWhen = -1;
    return v;
  }

  static void CheckChild(Child? want, Child? got, string ctx) {
    if ((want == null) != (got == null)) throw new Exception(ctx + " null mismatch");
    if (want == null || got == null) return;
    if (want.ID != got.ID || want.Text != got.Text || !want.Scores.SequenceEqual(got.Scores))
      throw new Exception(ctx + " child mismatch");
  }

  static void Verify(Root want, Root got, string producer) {
    if (got.S != want.S || got.EmptyS != want.EmptyS || got.Flag != want.Flag ||
        got.I != want.I || got.U != want.U || got.PtrVal != want.PtrVal ||
        got.I8 != want.I8 || got.I16 != want.I16 || got.I32 != want.I32 ||
        got.I64Min != want.I64Min || got.I64Max != want.I64Max ||
        got.Count != want.Count || got.U16 != want.U16 || got.U32 != want.U32 ||
        got.U64Max != want.U64Max || got.F32 != want.F32 || got.F64 != want.F64 ||
        got.R != want.R)
      throw new Exception(producer + " scalar mismatch");
    if (!got.Fixed.SequenceEqual(want.Fixed) || !got.Numbers.SequenceEqual(want.Numbers))
      throw new Exception(producer + " fixed mismatch");
    if (got.FixedChildren.Count != want.FixedChildren.Count) throw new Exception(producer + " fc len");
    for (int i = 0; i < want.FixedChildren.Count; i++) CheckChild(want.FixedChildren[i], got.FixedChildren[i], producer + " fc");
    if (!got.Raw.SequenceEqual(want.Raw) || !got.EmptyRaw.SequenceEqual(want.EmptyRaw) ||
        got.Children.Count != want.Children.Count || got.EmptyChildren.Count != 0)
      throw new Exception(producer + " slice mismatch");
    for (int i = 0; i < want.Children.Count; i++) CheckChild(want.Children[i], got.Children[i], producer + " ch");
    if (got.Groups.Count != 1 || !got.Groups[0].SequenceEqual(want.Groups[0]) ||
        got.Matrix.Count != want.Matrix.Count)
      throw new Exception(producer + " groups/matrix mismatch");
    for (int i = 0; i < want.Matrix.Count; i++) {
      if (!got.Matrix[i].SequenceEqual(want.Matrix[i])) throw new Exception(producer + " matrix row");
    }
    CheckChild(want.P, got.P, producer + " P");
    CheckChild(want.NilP, got.NilP, producer + " NilP");
    if (got.OptNums == null || want.OptNums == null || !got.OptNums.SequenceEqual(want.OptNums))
      throw new Exception(producer + " OptNums mismatch");
    if (got.Dict.Count != want.Dict.Count || got.EmptyDict.Count != 0) throw new Exception(producer + " dict len");
    foreach (var kv in want.Dict) CheckChild(kv.Value, got.Dict[kv.Key], producer + " dict " + kv.Key);
    if (got.MapSlices.Count != want.MapSlices.Count) throw new Exception(producer + " mapslices len");
    foreach (var kv in want.MapSlices) {
      if (!got.MapSlices[kv.Key].SequenceEqual(kv.Value)) throw new Exception(producer + " mapslices " + kv.Key);
    }
    if (got.PtrMap.Count != want.PtrMap.Count) throw new Exception(producer + " ptrmap len");
    foreach (var kv in want.PtrMap) {
      if (!got.PtrMap.TryGetValue(kv.Key, out var gv)) throw new Exception(producer + " missing ptrmap key");
      CheckChild(kv.Value, gv, producer + " ptrmap");
    }
    if (got.Named.Value.Count != want.Named.Value.Count ||
        got.Named.Value["n1"] != -5 || got.Named.Value["n2"] != 42 ||
        got.When != want.When || got.NegWhen != want.NegWhen)
      throw new Exception(producer + " named/time mismatch");
  }

  public static void Main() {
    var want = MakeRoot();
    var mode = Environment.GetEnvironmentVariable("BENC_CROSS_MODE");
    if (mode == "encode") {
      var wire = new byte[want.Size()];
      Span<byte> w = wire;
      want.Marshal(ref w);
      if (!w.IsEmpty) throw new Exception("marshal len mismatch");
      Console.WriteLine("WIRE=" + Convert.ToHexString(wire).ToLowerInvariant());
      return;
    }
    if (mode != "decode") throw new Exception("unknown mode: " + mode);
    foreach (var line in File.ReadAllLines("wires.txt")) {
      int eq = line.IndexOf('=');
      if (eq < 0) continue;
      var producer = line.Substring(0, eq).Trim();
      var wire = Convert.FromHexString(line.Substring(eq + 1).Trim());
      ReadOnlySpan<byte> rd = wire;
      var got = Root.Unmarshal(ref rd);
      if (!rd.IsEmpty) throw new Exception(producer + " trailing bytes");
      Verify(want, got, producer);
    }
  }
}
