import dev.benc.{BstdError, DecodeDepth}
import java.nio.file.{Files, Path}
import java.util.HexFormat

object BencHardening:
  def main(args: Array[String]): Unit =
    val hexFmt = HexFormat.of()
    val lines = Files.readAllLines(Path.of("wires.txt"))
    val wires = scala.collection.mutable.Map[String, Array[Byte]]()
    lines.forEach { line =>
      val eq = line.indexOf('=')
      if eq >= 0 then
        wires(line.substring(0, eq).trim) = hexFmt.parseHex(line.substring(eq + 1).trim)
    }

    val valid = wires("valid")
    val ok = Root.codec.readWithDepth(0, valid, new DecodeDepth(128))
    assert(ok.exists(_._1 == valid.length))

    val d1 = Root.codec.readWithDepth(0, valid, new DecodeDepth(1))
    assert(d1 == Left(BstdError.DecodeLimit), s"got $d1")

    for name <- Seq("bad_utf8", "bad_term", "dup_key", "mid_err") do
      val res = Root.codec.read(0, wires(name))
      assert(res.isLeft, s"expected Left for $name, got $res")

    for name <- Seq("trunc_end", "trunc_fixed", "trunc_numbers") do
      val res = Root.codec.read(0, wires(name))
      assert(res match {
        case Left(_: BstdError.BufferTooSmall) => true
        case _ => false
      }, s"expected BufferTooSmall for $name, got $res")

    val out = new Array[Byte](4096)
    val badFixed = Root().copy(Fixed = Array[Byte](1, 2))
    assert(try { Root.codec.size(badFixed); false } catch { case _: IllegalArgumentException => true })
    assert(try { Root.codec.write(0, out, badFixed); false } catch { case _: IllegalArgumentException => true })

    val badNumbers = Root().copy(Numbers = Seq(-2))
    assert(try { Root.codec.size(badNumbers); false } catch { case _: IllegalArgumentException => true })
    assert(try { Root.codec.write(0, out, badNumbers); false } catch { case _: IllegalArgumentException => true })
