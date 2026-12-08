import java.lang.management.ManagementFactory;
import java.math.BigInteger;
import java.time.Instant;
import java.util.*;
import main.com.benc.Bstd;

class BencBench {
  static long threadAllocatedBytes() {
    var bean = (com.sun.management.ThreadMXBean) ManagementFactory.getThreadMXBean();
    return bean.getThreadAllocatedBytes(Thread.currentThread().threadId());
  }

  static void measure(String op, int iters, Runnable fn) {
    for (int i = 0; i < 5000; i++) fn.run();
    long b0 = threadAllocatedBytes();
    long t0 = System.nanoTime();
    for (int i = 0; i < iters; i++) fn.run();
    long t1 = System.nanoTime();
    long b1 = threadAllocatedBytes();
    long bytesPerOp = Math.max(0L, (b1 - b0) / iters);
    double nsPerOp = (double) (t1 - t0) / iters;
    long allocsPerOp = bytesPerOp == 0 ? 0L : -1L;
    System.out.printf(Locale.ROOT, "java %s: %.2f ns/op, %d allocs/op, %d B/op%n", op, nsPerOp, allocsPerOp, bytesPerOp);
  }

  static volatile long sink = 0;

  public static void main(String[] args) throws Exception {
    Flat f = new Flat();
    f.Flag = true; f.I = -7L; f.U = BigInteger.valueOf(300); f.PtrVal = BigInteger.valueOf(9001);
    f.I8 = (byte) -42; f.I16 = (short) -1234; f.I32 = -123456; f.I64 = Long.MAX_VALUE;
    f.Count = 201; f.U16 = 65000; f.U32 = 4000000000L; f.U64 = new BigInteger("18446744073709551615");
    f.F32 = -12.5f; f.F64 = 12345.625d; f.R = 1071;
    f.Fixed = new byte[] {1, 2, 3}; f.Numbers = Arrays.asList(-2, 5);
    f.When = Instant.ofEpochSecond(123456789, 123);
    byte[] flatBuf = new byte[f.size()];
    if (f.marshal(0, flatBuf) != flatBuf.length) throw new AssertionError();

    Root r = new Root();
    r.S = "A\0B"; r.Flag = true; r.I = -7L;
    r.Fixed = new byte[] {1, 2, 3}; r.Numbers = Arrays.asList(-2, 5);
    Child fc1 = new Child(); fc1.ID = 11L; fc1.Text = "fc1"; fc1.Scores = new byte[] {1, 2};
    Child fc2 = new Child(); fc2.ID = 12L; fc2.Text = "fc2"; fc2.Scores = new byte[] {3};
    r.FixedChildren = Arrays.asList(fc1, fc2);
    r.Raw = new byte[] {0, (byte) 255, 42};
    Child ch = new Child(); ch.ID = -9L; ch.Text = "x"; ch.Scores = new byte[] {4, 5};
    r.Children.add(ch);
    r.Matrix.add(Arrays.asList(1, -2)); r.Matrix.add(Arrays.asList(3, 4));
    Child p = new Child(); p.ID = 3L; p.Text = "p"; p.Scores = new byte[] {6};
    r.P = p;
    r.OptNums = Arrays.asList(-10, 20);
    Child d1 = new Child(); d1.ID = 4L; d1.Text = "z"; d1.Scores = new byte[] {7};
    Child d2 = new Child(); d2.ID = 5L; d2.Text = "w"; d2.Scores = new byte[] {8};
    r.Dict.put("alpha", d1); r.Dict.put("beta", d2);
    r.MapSlices.put("ms", Arrays.asList(-3, 7));
    r.Named.value.put("n1", -5); r.Named.value.put("n2", 42);
    r.When = Instant.ofEpochSecond(123456789, 123);
    byte[] rootBuf = new byte[r.size()];
    if (r.marshal(0, rootBuf) != rootBuf.length) throw new AssertionError();

    var depth = new Bstd.DecodeDepth();
    measure("Flat.Size", 50000, () -> sink += f.size());
    measure("Flat.Marshal", 50000, () -> sink += f.marshal(0, flatBuf));
    measure("Flat.UnmarshalWithDepth", 20000, () -> {
      try {
        sink += Flat.unmarshalWithDepth(0, flatBuf, depth).value().I64;
      } catch (Exception e) { throw new RuntimeException(e); }
    });
    measure("Root.Size", 20000, () -> sink += r.size());
    measure("Root.Marshal", 20000, () -> sink += r.marshal(0, rootBuf));
    measure("Root.UnmarshalWithDepth", 5000, () -> {
      try {
        sink += Root.unmarshalWithDepth(0, rootBuf, depth).value().Dict.size();
      } catch (Exception e) { throw new RuntimeException(e); }
    });
  }
}
