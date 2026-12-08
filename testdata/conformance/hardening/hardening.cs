using System;
using System.Collections.Generic;
using System.IO;
using Bstd;

public static class BencHardening {
  public static void Main() {
    var wires = new Dictionary<string, byte[]>();
    foreach (var line in File.ReadAllLines("wires.txt")) {
      int eq = line.IndexOf('=');
      if (eq < 0) continue;
      wires[line.Substring(0, eq).Trim()] = Convert.FromHexString(line.Substring(eq + 1).Trim());
    }
    var valid = wires["valid"];

    {
      ReadOnlySpan<byte> rd = valid;
      Root.UnmarshalWithDepth(ref rd, new DecodeDepth(128));
      if (!rd.IsEmpty) throw new Exception("valid did not consume all bytes");
    }

    {
      ReadOnlySpan<byte> rd = valid;
      try {
        Root.UnmarshalWithDepth(ref rd, new DecodeDepth(1));
        throw new Exception("expected BstdDecodeLimitException");
      } catch (BstdDecodeLimitException) {
        if (rd.Length != valid.Length) throw new Exception("DecodeDepth(1) moved cursor");
      }
    }

    foreach (var name in new[] { "bad_utf8", "bad_term", "dup_key", "mid_err" }) {
      var buf = wires[name];
      ReadOnlySpan<byte> rd = buf;
      try {
        Root.Unmarshal(ref rd);
        throw new Exception("expected BstdException for " + name);
      } catch (BstdException) {
        if (rd.Length != buf.Length) throw new Exception(name + " moved cursor");
      }
    }

    foreach (var name in new[] { "trunc_end", "trunc_fixed", "trunc_numbers" }) {
      var buf = wires[name];
      ReadOnlySpan<byte> rd = buf;
      try {
        Root.Unmarshal(ref rd);
        throw new Exception("expected BstdBufferTooSmallException for " + name);
      } catch (BstdBufferTooSmallException) {
        if (rd.Length != buf.Length) throw new Exception(name + " moved cursor");
      }
    }

    byte[] scratch = new byte[4096];
    var r1 = new Root();
    r1.Fixed = new byte[] { 1, 2 };
    try { r1.Size(); throw new Exception("expected ArgumentException for Fixed Size"); } catch (ArgumentException) {}
    try { Span<byte> w = scratch; r1.Marshal(ref w); throw new Exception("expected ArgumentException for Fixed Marshal"); } catch (ArgumentException) {}

    var r2 = new Root();
    r2.Numbers = new List<int> { -2 };
    try { r2.Size(); throw new Exception("expected ArgumentException for Numbers Size"); } catch (ArgumentException) {}
    try { Span<byte> w = scratch; r2.Marshal(ref w); throw new Exception("expected ArgumentException for Numbers Marshal"); } catch (ArgumentException) {}
  }
}
