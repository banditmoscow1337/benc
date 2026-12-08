import java.time.Instant

object BencValue:
  def main(args: Array[String]): Unit =
    val v = Root(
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
        Child(ID = 11, Text = "fc1", Scores = Array[Byte](1, 2)),
        Child(ID = 12, Text = "fc2", Scores = Array.emptyByteArray)
      ),
      Raw = Array[Byte](0, 255.toByte),
      EmptyRaw = Array.emptyByteArray,
      Children = Seq(Child(ID = -9, Text = "x", Scores = Array[Byte](4, 5))),
      EmptyChildren = Seq.empty,
      Groups = Seq(Array[Byte](0, 1)),
      Matrix = Seq(Seq(1, -2), Seq.empty, Seq(3)),
      P = Some(Child(ID = 3, Text = "p", Scores = Array[Byte](6))),
      NilP = None,
      OptNums = Some(Seq(-10, 20)),
      Dict = Map("d" -> Child(ID = 4, Text = "z", Scores = Array[Byte](7))),
      EmptyDict = Map.empty,
      MapSlices = Map("ms" -> Seq(-3, 7)),
      PtrMap = Map(-1L -> Some(Child(ID = 8, Text = "pm", Scores = Array[Byte](9)))),
      Named = Labels(Map("n" -> -5)),
      When = Instant.ofEpochSecond(123456789, 123),
      NegWhen = Instant.ofEpochSecond(-1, 999999999)
    )
    val wire = new Array[Byte](Root.codec.size(v))
    assert(Root.codec.write(0, wire, v) == wire.length)
    val (end, copy) = Root.codec.read(0, wire).toOption.get
    assert(end == wire.length)
    assert(copy.S == v.S && copy.EmptyS.isEmpty && copy.Flag)
    assert(copy.I64Min == Long.MinValue && copy.I64Max == Long.MaxValue && copy.U64Max == -1L)
    assert(copy.When == v.When && copy.NegWhen == v.NegWhen)
    assert(copy.NilP.isEmpty && copy.OptNums.contains(Seq(-10, 20)) && copy.Matrix == v.Matrix)
    assert(copy.PtrMap(-1L).exists(_.ID == 8L))
    val again = new Array[Byte](Root.codec.size(copy))
    assert(Root.codec.write(0, again, copy) == again.length && wire.sameElements(again))
    println("WIRE=" + java.util.HexFormat.of().formatHex(wire))
