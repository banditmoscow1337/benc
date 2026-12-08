import java.math.BigInteger;
import java.nio.file.*;
import java.time.Instant;
import java.util.*;

class BencCross {
  static Child mkChild(long id, String text, byte... scores) {
    Child c = new Child();
    c.ID = id;
    c.Text = text;
    c.Scores = scores;
    return c;
  }

  static Root makeRoot() {
    Root v = new Root();
    v.S = "A\0B";
    v.EmptyS = "";
    v.Flag = true;
    v.I = -7L;
    v.U = BigInteger.valueOf(300);
    v.PtrVal = BigInteger.valueOf(9001);
    v.I8 = (byte) -42;
    v.I16 = (short) -1234;
    v.I32 = -123456;
    v.I64Min = Long.MIN_VALUE;
    v.I64Max = Long.MAX_VALUE;
    v.Count = 201;
    v.U16 = 65000;
    v.U32 = 4000000000L;
    v.U64Max = new BigInteger("18446744073709551615");
    v.F32 = -12.5f;
    v.F64 = 12345.625d;
    v.R = 1071;
    v.Fixed = new byte[] {1, 2, 3};
    v.Numbers = Arrays.asList(-2, 5);
    v.FixedChildren = Arrays.asList(
        mkChild(11L, "fc1", (byte) 1, (byte) 2),
        mkChild(12L, "fc2"));
    v.Raw = new byte[] {0, (byte) 255};
    v.EmptyRaw = new byte[] {};
    v.Children.add(mkChild(-9L, "x", (byte) 4, (byte) 5));
    v.Groups.add(new byte[] {0, 1});
    v.Matrix.add(Arrays.asList(1, -2));
    v.Matrix.add(Collections.emptyList());
    v.Matrix.add(Collections.singletonList(3));
    v.P = mkChild(3L, "p", (byte) 6);
    v.NilP = null;
    v.OptNums = Arrays.asList(-10, 20);
    v.Dict.put("alpha", mkChild(101L, "a\0" + "1", (byte) 1, (byte) 2));
    v.Dict.put("beta", mkChild(-202L, ""));
    v.Dict.put("gamma", mkChild(303L, "\u043f\u0440\u0438\u0432\u0435\u0442", (byte) 255));
    v.MapSlices.put("k1", Arrays.asList(-3, 0, 7));
    v.MapSlices.put("k2", Collections.emptyList());
    v.PtrMap.put(BigInteger.ZERO, null);
    v.PtrMap.put(v.U64Max, mkChild(8L, "pm", (byte) 9));
    v.Named.value.put("n1", -5);
    v.Named.value.put("n2", 42);
    v.When = Instant.ofEpochSecond(123456789, 123);
    v.NegWhen = Instant.ofEpochSecond(-1, 999999999);
    return v;
  }

  static void assertChildEq(Child want, Child got, String ctx) {
    if ((want == null) != (got == null)) throw new AssertionError(ctx + " null mismatch");
    if (want == null) return;
    if (!want.ID.equals(got.ID) || !want.Text.equals(got.Text) || !Arrays.equals(want.Scores, got.Scores)) {
      throw new AssertionError(ctx + " child mismatch");
    }
  }

  static void verify(Root want, Root got, String producer) {
    if (!want.S.equals(got.S) || !want.EmptyS.equals(got.EmptyS) || !want.Flag.equals(got.Flag) ||
        !want.I.equals(got.I) || !want.U.equals(got.U) || !want.PtrVal.equals(got.PtrVal) ||
        !want.I8.equals(got.I8) || !want.I16.equals(got.I16) || !want.I32.equals(got.I32) ||
        !want.I64Min.equals(got.I64Min) || !want.I64Max.equals(got.I64Max) ||
        !want.Count.equals(got.Count) || !want.U16.equals(got.U16) || !want.U32.equals(got.U32) ||
        !want.U64Max.equals(got.U64Max) || !want.F32.equals(got.F32) || !want.F64.equals(got.F64) ||
        !want.R.equals(got.R)) {
      throw new AssertionError(producer + " scalar mismatch");
    }
    if (!Arrays.equals(want.Fixed, got.Fixed) || !want.Numbers.equals(got.Numbers) ||
        want.FixedChildren.size() != got.FixedChildren.size()) {
      throw new AssertionError(producer + " fixed mismatch");
    }
    for (int i = 0; i < want.FixedChildren.size(); i++) {
      assertChildEq(want.FixedChildren.get(i), got.FixedChildren.get(i), producer + " fc[" + i + "]");
    }
    if (!Arrays.equals(want.Raw, got.Raw) || !Arrays.equals(want.EmptyRaw, got.EmptyRaw) ||
        want.Children.size() != got.Children.size() || !got.EmptyChildren.isEmpty()) {
      throw new AssertionError(producer + " slice mismatch");
    }
    for (int i = 0; i < want.Children.size(); i++) {
      assertChildEq(want.Children.get(i), got.Children.get(i), producer + " ch[" + i + "]");
    }
    if (want.Groups.size() != got.Groups.size() || !Arrays.equals(want.Groups.get(0), got.Groups.get(0)) ||
        !want.Matrix.equals(got.Matrix)) {
      throw new AssertionError(producer + " nested slice mismatch");
    }
    assertChildEq(want.P, got.P, producer + " P");
    assertChildEq(want.NilP, got.NilP, producer + " NilP");
    if (!want.OptNums.equals(got.OptNums)) throw new AssertionError(producer + " OptNums mismatch");
    if (!want.Dict.keySet().equals(got.Dict.keySet()) || !got.EmptyDict.isEmpty()) {
      throw new AssertionError(producer + " Dict keys mismatch");
    }
    for (String k : want.Dict.keySet()) {
      assertChildEq(want.Dict.get(k), got.Dict.get(k), producer + " dict " + k);
    }
    if (!want.MapSlices.equals(got.MapSlices)) throw new AssertionError(producer + " MapSlices mismatch");
    if (!want.PtrMap.keySet().equals(got.PtrMap.keySet())) throw new AssertionError(producer + " PtrMap keys mismatch");
    for (BigInteger k : want.PtrMap.keySet()) {
      assertChildEq(want.PtrMap.get(k), got.PtrMap.get(k), producer + " ptrmap " + k);
    }
    if (!want.Named.value.equals(got.Named.value) || !want.When.equals(got.When) || !want.NegWhen.equals(got.NegWhen)) {
      throw new AssertionError(producer + " named/time mismatch");
    }
  }

  public static void main(String[] args) throws Exception {
    Root want = makeRoot();
    String mode = System.getenv("BENC_CROSS_MODE");
    if ("encode".equals(mode)) {
      byte[] wire = new byte[want.size()];
      if (want.marshal(0, wire) != wire.length) throw new AssertionError("marshal len mismatch");
      System.out.println("WIRE=" + HexFormat.of().formatHex(wire));
      return;
    }
    if (!"decode".equals(mode)) throw new AssertionError("unknown mode: " + mode);
    for (String line : Files.readAllLines(Path.of("wires.txt"))) {
      int eq = line.indexOf('=');
      if (eq < 0) continue;
      String producer = line.substring(0, eq).trim();
      byte[] wire = HexFormat.of().parseHex(line.substring(eq + 1).trim());
      var res = Root.unmarshal(0, wire);
      if (res.newOffset() != wire.length) throw new AssertionError(producer + " trailing bytes");
      verify(want, res.value(), producer);
    }
  }
}
