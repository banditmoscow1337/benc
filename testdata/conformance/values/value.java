import java.math.BigInteger;
import java.time.Instant;
import java.util.Arrays;
import java.util.Collections;

class BencValue {
  public static void main(String[] args) throws Exception {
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

    Child fc1 = new Child(); fc1.ID = 11L; fc1.Text = "fc1"; fc1.Scores = new byte[] {1, 2};
    Child fc2 = new Child(); fc2.ID = 12L; fc2.Text = "fc2"; fc2.Scores = new byte[] {};
    v.FixedChildren = Arrays.asList(fc1, fc2);

    v.Raw = new byte[] {0, (byte) 255};
    v.EmptyRaw = new byte[] {};

    Child ch = new Child(); ch.ID = -9L; ch.Text = "x"; ch.Scores = new byte[] {4, 5};
    v.Children.add(ch);
    v.Groups.add(new byte[] {0, 1});
    v.Matrix.add(Arrays.asList(1, -2));
    v.Matrix.add(Collections.emptyList());
    v.Matrix.add(Collections.singletonList(3));

    Child pointed = new Child(); pointed.ID = 3L; pointed.Text = "p"; pointed.Scores = new byte[] {6};
    v.P = pointed;
    v.NilP = null;
    v.OptNums = Arrays.asList(-10, 20);

    Child mapped = new Child(); mapped.ID = 4L; mapped.Text = "z"; mapped.Scores = new byte[] {7};
    v.Dict.put("d", mapped);
    v.MapSlices.put("ms", Arrays.asList(-3, 7));

    Child pm = new Child(); pm.ID = 8L; pm.Text = "pm"; pm.Scores = new byte[] {9};
    v.PtrMap.put(new BigInteger("18446744073709551615"), pm);

    v.Named.value.put("n", -5);
    v.When = Instant.ofEpochSecond(123456789, 123);
    v.NegWhen = Instant.ofEpochSecond(-1, 999999999);

    byte[] wire = new byte[v.size()];
    if (v.marshal(0, wire) != wire.length) throw new AssertionError("size mismatch");
    var decoded = Root.unmarshal(0, wire);
    Root copy = decoded.value();
    if (decoded.newOffset() != wire.length) throw new AssertionError("offset mismatch");
    if (!copy.S.equals(v.S) || !copy.EmptyS.isEmpty() || !copy.Flag) throw new AssertionError("string/bool mismatch");
    if (copy.I64Min != Long.MIN_VALUE || copy.I64Max != Long.MAX_VALUE || !copy.U64Max.equals(v.U64Max)) throw new AssertionError("64-bit extreme mismatch");
    if (!copy.When.equals(v.When) || !copy.NegWhen.equals(v.NegWhen)) throw new AssertionError("time mismatch");
    if (copy.NilP != null || !copy.OptNums.equals(v.OptNums)) throw new AssertionError("pointer mismatch");
    if (copy.PtrMap.get(v.U64Max) == null || copy.PtrMap.get(v.U64Max).ID != 8L) throw new AssertionError("ptrmap mismatch");

    byte[] again = new byte[copy.size()];
    if (copy.marshal(0, again) != again.length || !Arrays.equals(wire, again)) throw new AssertionError("roundtrip mismatch");
    System.out.println(java.util.HexFormat.of().formatHex(wire));
  }
}
