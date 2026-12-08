import dev.benc.DecodeDepth
import java.lang.management.ManagementFactory
import java.time.Instant
import java.util.Locale

object BencBench:
  @volatile private var sink: Long = 0L

  private def threadAllocatedBytes(): Long =
    val bean = ManagementFactory.getThreadMXBean().asInstanceOf[com.sun.management.ThreadMXBean]
    bean.getThreadAllocatedBytes(Thread.currentThread().threadId())

  private def measure(op: String, iters: Int)(body: => Unit): Unit =
    var i = 0
    while i < 5000 do { body; i += 1 }
    val b0 = threadAllocatedBytes()
    val t0 = System.nanoTime()
    i = 0
    while i < iters do { body; i += 1 }
    val t1 = System.nanoTime()
    val b1 = threadAllocatedBytes()
    val bytesPerOp = math.max(0L, (b1 - b0) / iters)
    val nsPerOp = (t1 - t0).toDouble / iters
    val allocsPerOp = if bytesPerOp == 0L then 0L else -1L
    println(String.format(Locale.ROOT, "scala %s: %.2f ns/op, %d allocs/op, %d B/op", op, nsPerOp, allocsPerOp, bytesPerOp))

  def main(args: Array[String]): Unit =
    val f = Flat(
      Flag = true, I = -7L, U = 300L, PtrVal = 9001L,
      I8 = (-42).toByte, I16 = (-1234).toShort, I32 = -123456, I64 = Long.MaxValue,
      Count = 201.toShort, U16 = 65000, U32 = 4000000000L, U64 = -1L,
      F32 = -12.5f, F64 = 12345.625d, R = 1071,
      Fixed = Array[Byte](1, 2, 3), Numbers = Seq(-2, 5),
      When = Instant.ofEpochSecond(123456789, 123)
    )
    val flatBuf = new Array[Byte](Flat.codec.size(f))
    assert(Flat.codec.write(0, flatBuf, f) == flatBuf.length)

    val r = Root(
      S = "A\u0000B", Flag = true, I = -7L,
      Fixed = Array[Byte](1, 2, 3), Numbers = Seq(-2, 5),
      FixedChildren = Seq(
        Child(ID = 11L, Text = "fc1", Scores = Array[Byte](1, 2)),
        Child(ID = 12L, Text = "fc2", Scores = Array[Byte](3))
      ),
      Raw = Array[Byte](0, 255.toByte, 42),
      Children = Seq(Child(ID = -9L, Text = "x", Scores = Array[Byte](4, 5))),
      Matrix = Seq(Seq(1, -2), Seq(3, 4)),
      P = Some(Child(ID = 3L, Text = "p", Scores = Array[Byte](6))),
      OptNums = Some(Seq(-10, 20)),
      Dict = Map(
        "alpha" -> Child(ID = 4L, Text = "z", Scores = Array[Byte](7)),
        "beta" -> Child(ID = 5L, Text = "w", Scores = Array[Byte](8))
      ),
      MapSlices = Map("ms" -> Seq(-3, 7)),
      Named = Labels(Map("n1" -> -5, "n2" -> 42)),
      When = Instant.ofEpochSecond(123456789, 123)
    )
    val rootBuf = new Array[Byte](Root.codec.size(r))
    assert(Root.codec.write(0, rootBuf, r) == rootBuf.length)

    val depth = new DecodeDepth()
    measure("Flat.Size", 50000) { sink += Flat.codec.size(f) }
    measure("Flat.Marshal", 50000) { sink += Flat.codec.write(0, flatBuf, f) }
    measure("Flat.UnmarshalWithDepth", 20000) { sink += Flat.codec.readWithDepth(0, flatBuf, depth).toOption.get._2.I64 }
    measure("Root.Size", 20000) { sink += Root.codec.size(r) }
    measure("Root.Marshal", 20000) { sink += Root.codec.write(0, rootBuf, r) }
    measure("Root.UnmarshalWithDepth", 5000) { sink += Root.codec.readWithDepth(0, rootBuf, depth).toOption.get._2.Dict.size }
