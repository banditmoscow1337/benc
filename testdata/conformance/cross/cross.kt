import java.io.File
import java.time.Instant
import java.util.HexFormat

private fun mkChild(id: Long, text: String, vararg scores: Byte): Child =
    Child().apply { ID = id; Text = text; Scores = scores }

private fun makeRoot(): Root {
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
        mkChild(11L, "fc1", 1, 2),
        mkChild(12L, "fc2")
    )
    v.Raw = byteArrayOf(0, 255.toByte())
    v.EmptyRaw = byteArrayOf()
    v.Children = mutableListOf(mkChild(-9L, "x", 4, 5))
    v.EmptyChildren = mutableListOf()
    v.Groups = mutableListOf(byteArrayOf(0, 1))
    v.Matrix = mutableListOf(mutableListOf(1, -2), mutableListOf(), mutableListOf(3))
    v.P = mkChild(3L, "p", 6)
    v.NilP = null
    v.OptNums = mutableListOf(-10, 20)
    v.Dict["alpha"] = mkChild(101L, "a\u00001", 1, 2)
    v.Dict["beta"] = mkChild(-202L, "")
    v.Dict["gamma"] = mkChild(303L, "\u043f\u0440\u0438\u0432\u0435\u0442", 255.toByte())
    v.EmptyDict.clear()
    v.MapSlices["k1"] = mutableListOf(-3, 0, 7)
    v.MapSlices["k2"] = mutableListOf()
    v.PtrMap[0uL] = null
    v.PtrMap[ULong.MAX_VALUE] = mkChild(8L, "pm", 9)
    v.Named.value["n1"] = -5
    v.Named.value["n2"] = 42
    v.When = Instant.ofEpochSecond(123456789, 123)
    v.NegWhen = Instant.ofEpochSecond(-1, 999999999)
    return v
}

private fun checkChild(want: Child?, got: Child?, ctx: String) {
    check((want == null) == (got == null)) { "$ctx null mismatch" }
    if (want == null || got == null) return
    check(want.ID == got.ID && want.Text == got.Text && want.Scores.contentEquals(got.Scores)) {
        "$ctx child mismatch"
    }
}

private fun verify(want: Root, got: Root, producer: String) {
    check(
        got.S == want.S && got.EmptyS == want.EmptyS && got.Flag == want.Flag &&
        got.I == want.I && got.U == want.U && got.PtrVal == want.PtrVal &&
        got.I8 == want.I8 && got.I16 == want.I16 && got.I32 == want.I32 &&
        got.I64Min == want.I64Min && got.I64Max == want.I64Max &&
        got.Count == want.Count && got.U16 == want.U16 && got.U32 == want.U32 &&
        got.U64Max == want.U64Max && got.F32 == want.F32 && got.F64 == want.F64 &&
        got.R == want.R
    ) { "$producer scalar mismatch" }
    check(got.Fixed.contentEquals(want.Fixed) && got.Numbers == want.Numbers) { "$producer fixed mismatch" }
    check(got.FixedChildren.size == want.FixedChildren.size) { "$producer fc len mismatch" }
    for (i in want.FixedChildren.indices) checkChild(want.FixedChildren[i], got.FixedChildren[i], "$producer fc[$i]")
    check(got.Raw.contentEquals(want.Raw) && got.EmptyRaw.contentEquals(want.EmptyRaw)) { "$producer raw mismatch" }
    check(got.Children.size == want.Children.size && got.EmptyChildren.isEmpty()) { "$producer children mismatch" }
    for (i in want.Children.indices) checkChild(want.Children[i], got.Children[i], "$producer ch[$i]")
    check(got.Groups.size == want.Groups.size && got.Groups[0].contentEquals(want.Groups[0])) { "$producer groups mismatch" }
    check(got.Matrix == want.Matrix) { "$producer matrix mismatch" }
    checkChild(want.P, got.P, "$producer P")
    checkChild(want.NilP, got.NilP, "$producer NilP")
    check(got.OptNums == want.OptNums) { "$producer optnums mismatch" }
    check(got.Dict.keys == want.Dict.keys && got.EmptyDict.isEmpty()) { "$producer dict keys mismatch" }
    for ((k, v) in want.Dict) checkChild(v, got.Dict[k], "$producer dict $k")
    check(got.MapSlices == want.MapSlices) { "$producer mapslices mismatch" }
    check(got.PtrMap.keys == want.PtrMap.keys) { "$producer ptrmap keys mismatch" }
    for ((k, v) in want.PtrMap) checkChild(v, got.PtrMap[k], "$producer ptrmap $k")
    check(got.Named.value == want.Named.value && got.When == want.When && got.NegWhen == want.NegWhen) { "$producer named/time mismatch" }
}

fun main() {
    val want = makeRoot()
    when (System.getenv("BENC_CROSS_MODE")) {
        "encode" -> {
            val wire = ByteArray(want.size())
            check(want.marshal(wire, 0) == wire.size)
            println("WIRE=" + HexFormat.of().formatHex(wire))
        }
        "decode" -> {
            for (line in File("wires.txt").readLines()) {
                val eq = line.indexOf('=')
                if (eq < 0) continue
                val producer = line.substring(0, eq).trim()
                val wire = HexFormat.of().parseHex(line.substring(eq + 1).trim())
                val (end, got) = Root.unmarshal(wire, 0)
                check(end == wire.size) { "$producer trailing bytes" }
                verify(want, got, producer)
            }
        }
        else -> error("unknown BENC_CROSS_MODE")
    }
}
