import java.time.Instant

fun main() {
    val v = Root()
    v.S = "A\u0000B"
    v.EmptyS = ""
    v.Flag = true
    v.I = -7L
    v.U = 300uL
    v.PtrVal = 9001uL
    v.I8 = (-42).toByte()
    v.I16 = (-1234).toShort()
    v.I32 = -123456
    v.I64Min = Long.MIN_VALUE
    v.I64Max = Long.MAX_VALUE
    v.Count = 201u
    v.U16 = 65000u
    v.U32 = 4000000000u
    v.U64Max = ULong.MAX_VALUE
    v.F32 = -12.5f
    v.F64 = 12345.625
    v.R = 1071
    v.Fixed = byteArrayOf(1, 2, 3)
    v.Numbers = mutableListOf(-2, 5)
    v.FixedChildren = mutableListOf(
        Child().apply { ID = 11L; Text = "fc1"; Scores = byteArrayOf(1, 2) },
        Child().apply { ID = 12L; Text = "fc2"; Scores = byteArrayOf() }
    )
    v.Raw = byteArrayOf(0, 255.toByte())
    v.EmptyRaw = byteArrayOf()
    v.Children = mutableListOf(Child().apply { ID = -9L; Text = "x"; Scores = byteArrayOf(4, 5) })
    v.EmptyChildren = mutableListOf()
    v.Groups = mutableListOf(byteArrayOf(0, 1))
    v.Matrix = mutableListOf(mutableListOf(1, -2), mutableListOf(), mutableListOf(3))
    v.P = Child().apply { ID = 3L; Text = "p"; Scores = byteArrayOf(6) }
    v.NilP = null
    v.OptNums = mutableListOf(-10, 20)
    v.Dict["d"] = Child().apply { ID = 4L; Text = "z"; Scores = byteArrayOf(7) }
    v.EmptyDict.clear()
    v.MapSlices["ms"] = mutableListOf(-3, 7)
    v.PtrMap[ULong.MAX_VALUE] = Child().apply { ID = 8L; Text = "pm"; Scores = byteArrayOf(9) }
    v.Named.value["n"] = -5
    v.When = Instant.ofEpochSecond(123456789, 123)
    v.NegWhen = Instant.ofEpochSecond(-1, 999999999)

    val wire = ByteArray(v.size())
    check(v.marshal(wire, 0) == wire.size)
    val (end, copy) = Root.unmarshal(wire, 0)
    check(end == wire.size)
    check(copy.S == v.S && copy.EmptyS.isEmpty() && copy.Flag)
    check(copy.I64Min == Long.MIN_VALUE && copy.I64Max == Long.MAX_VALUE && copy.U64Max == ULong.MAX_VALUE)
    check(copy.When == v.When && copy.NegWhen == v.NegWhen)
    check(copy.NilP == null && copy.OptNums == v.OptNums && copy.Matrix == v.Matrix)
    check(copy.PtrMap[ULong.MAX_VALUE]?.ID == 8L)

    val again = ByteArray(copy.size())
    check(copy.marshal(again, 0) == again.size && wire.contentEquals(again))
    println("WIRE=" + wire.joinToString("") { "%02x".format(it.toInt() and 0xff) })
}
