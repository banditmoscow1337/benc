import com.banditmoscow1337.bstd.*
import java.io.File
import java.util.HexFormat

fun main() {
    val wires = mutableMapOf<String, ByteArray>()
    for (line in File("wires.txt").readLines()) {
        val eq = line.indexOf('=')
        if (eq < 0) continue
        wires[line.substring(0, eq).trim()] = HexFormat.of().parseHex(line.substring(eq + 1).trim())
    }
    val valid = wires.getValue("valid")

    val (end, _) = Root.unmarshalWithDepth(valid, 0, DecodeDepth(128))
    check(end == valid.size)

    try {
        Root.unmarshalWithDepth(valid, 0, DecodeDepth(1))
        error("expected BstdDecodeLimitException")
    } catch (_: BstdDecodeLimitException) {
    }

    for (name in listOf("bad_utf8", "bad_term", "dup_key", "mid_err")) {
        try {
            Root.unmarshal(wires.getValue(name), 0)
            error("expected BstdException for $name")
        } catch (_: BstdException) {
        }
    }

    for (name in listOf("trunc_end", "trunc_fixed", "trunc_numbers")) {
        try {
            Root.unmarshal(wires.getValue(name), 0)
            error("expected BstdBufferTooSmallException for $name")
        } catch (_: BstdBufferTooSmallException) {
        }
    }

    val out = ByteArray(4096)
    val r1 = Root()
    r1.Fixed = byteArrayOf(1, 2)
    try { r1.size(); error("expected IllegalArgumentException") } catch (_: IllegalArgumentException) {}
    try { r1.marshal(out, 0); error("expected IllegalArgumentException") } catch (_: IllegalArgumentException) {}

    val r2 = Root()
    r2.Numbers = mutableListOf(-2)
    try { r2.size(); error("expected IllegalArgumentException") } catch (_: IllegalArgumentException) {}
    try { r2.marshal(out, 0); error("expected IllegalArgumentException") } catch (_: IllegalArgumentException) {}
}
