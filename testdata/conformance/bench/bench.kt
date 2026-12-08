import com.banditmoscow1337.bstd.DecodeDepth
import java.lang.management.ManagementFactory
import java.time.Instant
import java.util.Locale

private fun threadAllocatedBytes(): Long {
    val bean = ManagementFactory.getThreadMXBean() as com.sun.management.ThreadMXBean
    return bean.getThreadAllocatedBytes(Thread.currentThread().threadId())
}

@Volatile private var sink: Long = 0L

private fun measure(op: String, iters: Int, body: () -> Unit) {
    repeat(5000) { body() }
    val b0 = threadAllocatedBytes()
    val t0 = System.nanoTime()
    repeat(iters) { body() }
    val t1 = System.nanoTime()
    val b1 = threadAllocatedBytes()
    val bytesPerOp = maxOf(0L, (b1 - b0) / iters)
    val nsPerOp = (t1 - t0).toDouble() / iters
    val allocsPerOp = if (bytesPerOp == 0L) 0L else -1L
    println(String.format(Locale.ROOT, "kt %s: %.2f ns/op, %d allocs/op, %d B/op", op, nsPerOp, allocsPerOp, bytesPerOp))
}

fun main() {
    val f = Flat().apply {
        Flag = true; I = -7L; U = 300uL; PtrVal = 9001uL
        I8 = (-42).toByte(); I16 = (-1234).toShort(); I32 = -123456; I64 = Long.MAX_VALUE
        Count = 201u; U16 = 65000u; U32 = 4000000000u; U64 = ULong.MAX_VALUE
        F32 = -12.5f; F64 = 12345.625; R = 1071
        Fixed = byteArrayOf(1, 2, 3); Numbers = mutableListOf(-2, 5)
        When = Instant.ofEpochSecond(123456789, 123)
    }
    val flatBuf = ByteArray(f.size())
    check(f.marshal(flatBuf, 0) == flatBuf.size)

    val r = Root().apply {
        S = "A\u0000B"; Flag = true; I = -7L
        Fixed = byteArrayOf(1, 2, 3); Numbers = mutableListOf(-2, 5)
        FixedChildren = mutableListOf(
            Child().apply { ID = 11L; Text = "fc1"; Scores = byteArrayOf(1, 2) },
            Child().apply { ID = 12L; Text = "fc2"; Scores = byteArrayOf(3) }
        )
        Raw = byteArrayOf(0, 255.toByte(), 42)
        Children = mutableListOf(Child().apply { ID = -9L; Text = "x"; Scores = byteArrayOf(4, 5) })
        Matrix = mutableListOf(mutableListOf(1, -2), mutableListOf(3, 4))
        P = Child().apply { ID = 3L; Text = "p"; Scores = byteArrayOf(6) }
        OptNums = mutableListOf(-10, 20)
        Dict["alpha"] = Child().apply { ID = 4L; Text = "z"; Scores = byteArrayOf(7) }
        Dict["beta"] = Child().apply { ID = 5L; Text = "w"; Scores = byteArrayOf(8) }
        MapSlices["ms"] = mutableListOf(-3, 7)
        Named.value["n1"] = -5; Named.value["n2"] = 42
        When = Instant.ofEpochSecond(123456789, 123)
    }
    val rootBuf = ByteArray(r.size())
    check(r.marshal(rootBuf, 0) == rootBuf.size)

    val depth = DecodeDepth()
    measure("Flat.Size", 50000) { sink += f.size() }
    measure("Flat.Marshal", 50000) { sink += f.marshal(flatBuf, 0) }
    measure("Flat.UnmarshalWithDepth", 20000) { sink += Flat.unmarshalWithDepth(flatBuf, 0, depth).second.I64 }
    measure("Root.Size", 20000) { sink += r.size() }
    measure("Root.Marshal", 20000) { sink += r.marshal(rootBuf, 0) }
    measure("Root.UnmarshalWithDepth", 5000) { sink += Root.unmarshalWithDepth(rootBuf, 0, depth).second.Dict.size }
}
