import java.nio.file.{Files, Path}
import java.time.Instant
import java.util.HexFormat

object BencCross:
  private def makeRoot(): Root = Root(
    S = "A\u0000B",
    EmptyS = "",
    Flag = true,
    I = -7L,
    U = 300L,
    PtrVal = 9001L,
    I8 = (-42).toByte,
    I16 = (-1234).toShort,
    I32 = -123456,
    I64Min = Long.MinValue,
    I64Max = Long.MaxValue,
    Count = 201.toShort,
    U16 = 65000,
    U32 = 4000000000L,
    U64Max = -1L,
    F32 = -12.5f,
    F64 = 12345.625d,
    R = 1071,
    Fixed = Array[Byte](1, 2, 3),
    Numbers = Seq(-2, 5),
    FixedChildren = Seq(
      Child(ID = 11L, Text = "fc1", Scores = Array[Byte](1, 2)),
      Child(ID = 12L, Text = "fc2", Scores = Array.emptyByteArray)
    ),
    Raw = Array[Byte](0, 255.toByte),
    EmptyRaw = Array.emptyByteArray,
    Children = Seq(Child(ID = -9L, Text = "x", Scores = Array[Byte](4, 5))),
    EmptyChildren = Seq.empty,
    Groups = Seq(Array[Byte](0, 1)),
    Matrix = Seq(Seq(1, -2), Seq.empty, Seq(3)),
    P = Some(Child(ID = 3L, Text = "p", Scores = Array[Byte](6))),
    NilP = None,
    OptNums = Some(Seq(-10, 20)),
    Dict = Map(
      "alpha" -> Child(ID = 101L, Text = "a\u00001", Scores = Array[Byte](1, 2)),
      "beta" -> Child(ID = -202L, Text = "", Scores = Array.emptyByteArray),
      "gamma" -> Child(ID = 303L, Text = "\u043f\u0440\u0438\u0432\u0435\u0442", Scores = Array[Byte](255.toByte))
    ),
    EmptyDict = Map.empty,
    MapSlices = Map("k1" -> Seq(-3, 0, 7), "k2" -> Seq.empty),
    PtrMap = Map(0L -> None, -1L -> Some(Child(ID = 8L, Text = "pm", Scores = Array[Byte](9)))),
    Named = Labels(Map("n1" -> -5, "n2" -> 42)),
    When = Instant.ofEpochSecond(123456789, 123),
    NegWhen = Instant.ofEpochSecond(-1, 999999999)
  )

  private def assertChildEq(want: Child, got: Child, ctx: String): Unit =
    assert(want.ID == got.ID && want.Text == got.Text && want.Scores.sameElements(got.Scores), ctx)

  private def verify(want: Root, got: Root, producer: String): Unit =
    assert(
      got.S == want.S && got.EmptyS == want.EmptyS && got.Flag == want.Flag &&
      got.I == want.I && got.U == want.U && got.PtrVal == want.PtrVal &&
      got.I8 == want.I8 && got.I16 == want.I16 && got.I32 == want.I32 &&
      got.I64Min == want.I64Min && got.I64Max == want.I64Max &&
      got.Count == want.Count && got.U16 == want.U16 && got.U32 == want.U32 &&
      got.U64Max == want.U64Max && got.F32 == want.F32 && got.F64 == want.F64 &&
      got.R == want.R,
      s"$producer scalars"
    )
    assert(got.Fixed.sameElements(want.Fixed) && got.Numbers == want.Numbers, s"$producer fixed")
    assert(got.FixedChildren.size == want.FixedChildren.size)
    want.FixedChildren.zip(got.FixedChildren).foreach((w, g) => assertChildEq(w, g, s"$producer fc"))
    assert(got.Raw.sameElements(want.Raw) && got.EmptyRaw.sameElements(want.EmptyRaw), s"$producer raw")
    assert(got.Children.size == want.Children.size && got.EmptyChildren.isEmpty)
    want.Children.zip(got.Children).foreach((w, g) => assertChildEq(w, g, s"$producer ch"))
    assert(got.Groups.size == want.Groups.size && got.Groups.head.sameElements(want.Groups.head))
    assert(got.Matrix == want.Matrix)
    assert(got.P.isDefined && want.P.isDefined)
    assertChildEq(want.P.get, got.P.get, s"$producer P")
    assert(got.NilP.isEmpty && got.OptNums == want.OptNums)
    assert(got.Dict.keySet == want.Dict.keySet && got.EmptyDict.isEmpty)
    want.Dict.foreach((k, w) => assertChildEq(w, got.Dict(k), s"$producer dict $k"))
    assert(got.MapSlices == want.MapSlices)
    assert(got.PtrMap.keySet == want.PtrMap.keySet)
    assert(got.PtrMap(0L).isEmpty)
    assert(got.PtrMap(-1L).isDefined)
    assertChildEq(want.PtrMap(-1L).get, got.PtrMap(-1L).get, s"$producer ptrmap -1")
    assert(got.Named == want.Named && got.When == want.When && got.NegWhen == want.NegWhen)

  def main(args: Array[String]): Unit =
    val want = makeRoot()
    val hexFmt = HexFormat.of()
    sys.env.getOrElse("BENC_CROSS_MODE", "") match
      case "encode" =>
        val wire = new Array[Byte](Root.codec.size(want))
        assert(Root.codec.write(0, wire, want) == wire.length)
        println("WIRE=" + hexFmt.formatHex(wire))
      case "decode" =>
        Files.readAllLines(Path.of("wires.txt")).forEach { line =>
          val eq = line.indexOf('=')
          if eq >= 0 then
            val producer = line.substring(0, eq).trim
            val wire = hexFmt.parseHex(line.substring(eq + 1).trim)
            val (end, got) = Root.codec.read(0, wire).toOption.get
            assert(end == wire.length, s"$producer trailing bytes")
            verify(want, got, producer)
        }
      case other => throw new RuntimeException(s"unknown mode: $other")
