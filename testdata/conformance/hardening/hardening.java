import java.nio.file.*;
import java.util.*;
import main.com.benc.*;

class BencHardening {
  static Map<String, byte[]> loadWires() throws Exception {
    Map<String, byte[]> map = new HashMap<>();
    for (String line : Files.readAllLines(Path.of("wires.txt"))) {
      int eq = line.indexOf('=');
      if (eq < 0) continue;
      map.put(line.substring(0, eq).trim(), HexFormat.of().parseHex(line.substring(eq + 1).trim()));
    }
    return map;
  }

  public static void main(String[] args) throws Exception {
    Map<String, byte[]> wires = loadWires();
    byte[] valid = wires.get("valid");

    var ok = Root.unmarshalWithDepth(0, valid, new Bstd.DecodeDepth(128));
    if (ok.newOffset() != valid.length) throw new AssertionError("valid offset mismatch");

    try {
      Root.unmarshalWithDepth(0, valid, new Bstd.DecodeDepth(1));
      throw new AssertionError("expected DecodeDepth limit failure");
    } catch (BencException e) {
      if (e.getMessage() == null || !e.getMessage().toLowerCase().contains("limit")) {
        throw new AssertionError("unexpected limit error: " + e.getMessage());
      }
    }

    for (String name : List.of("bad_utf8", "bad_term", "dup_key", "mid_err")) {
      try {
        Root.unmarshal(0, wires.get(name));
        throw new AssertionError("expected failure for " + name);
      } catch (BencException expected) {
      }
    }

    for (String name : List.of("trunc_end", "trunc_fixed", "trunc_numbers")) {
      try {
        Root.unmarshal(0, wires.get(name));
        throw new AssertionError("expected buffer-too-small for " + name);
      } catch (BencBufferTooSmallException expected) {
      }
    }

    byte[] out = new byte[4096];
    Root r1 = new Root();
    r1.Fixed = new byte[] {1, 2};
    try { r1.size(); throw new AssertionError("expected IllegalArgumentException for Fixed size"); } catch (IllegalArgumentException expected) {}
    try { r1.marshal(0, out); throw new AssertionError("expected IllegalArgumentException for Fixed marshal"); } catch (IllegalArgumentException expected) {}

    Root r2 = new Root();
    r2.Numbers = List.of(-2);
    try { r2.size(); throw new AssertionError("expected IllegalArgumentException for Numbers size"); } catch (IllegalArgumentException expected) {}
    try { r2.marshal(0, out); throw new AssertionError("expected IllegalArgumentException for Numbers marshal"); } catch (IllegalArgumentException expected) {}
  }
}
