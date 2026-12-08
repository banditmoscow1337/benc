import Foundation
import Bstd

private func parseHex(_ hex: String) -> [UInt8] {
  var bytes: [UInt8] = []
  bytes.reserveCapacity(hex.count / 2)
  var idx = hex.startIndex
  while idx < hex.endIndex {
    let next = hex.index(idx, offsetBy: 2)
    bytes.append(UInt8(hex[idx..<next], radix: 16)!)
    idx = next
  }
  return bytes
}

@main enum BencHardening {
  static func main() throws {
    let text = try String(contentsOfFile: "wires.txt", encoding: .utf8)
    var wires: [String: [UInt8]] = [:]
    for rawLine in text.split(whereSeparator: \.isNewline) {
      guard let eq = rawLine.firstIndex(of: "=") else { continue }
      let k = String(rawLine[..<eq]).trimmingCharacters(in: .whitespaces)
      let v = String(rawLine[rawLine.index(after: eq)...]).trimmingCharacters(in: .whitespaces)
      wires[k] = parseHex(v)
    }

    let valid = wires["valid"]!
    do {
      var n = 0
      _ = try Root.unmarshalWithDepth(at: &n, from: valid, depth: DecodeDepth(maxDepth: 128))
      precondition(n == valid.count)
    }

    do {
      let padded = [UInt8](repeating: 0xAA, count: 5) + valid
      var n = 5
      do {
        _ = try Root.unmarshalWithDepth(at: &n, from: padded, depth: DecodeDepth(maxDepth: 1))
        fatalError("expected BstdError.decodeLimit")
      } catch BstdError.decodeLimit {
        precondition(n == 5)
      }
    }

    for name in ["bad_utf8", "bad_term", "dup_key", "mid_err"] {
      let padded = [UInt8](repeating: 0xAA, count: 5) + wires[name]!
      var n = 5
      do {
        _ = try Root.unmarshal(at: &n, from: padded)
        fatalError("expected error for \(name)")
      } catch is BstdError {
        precondition(n == 5)
      }
    }

    for name in ["trunc_end", "trunc_fixed", "trunc_numbers"] {
      let padded = [UInt8](repeating: 0xAA, count: 5) + wires[name]!
      var n = 5
      do {
        _ = try Root.unmarshal(at: &n, from: padded)
        fatalError("expected bufferTooSmall for \(name)")
      } catch BstdError.bufferTooSmall {
        precondition(n == 5)
      }
    }

    var out = [UInt8](repeating: 0, count: 4096)
    var r1 = Root()
    r1.Fixed = [1, 2]
    do {
      var off = 0
      try r1.marshal(at: &off, into: &out)
      fatalError("expected BstdError.invalidData for Fixed")
    } catch BstdError.invalidData {}

    var r2 = Root()
    r2.Numbers = [-2]
    do {
      var off = 0
      try r2.marshal(at: &off, into: &out)
      fatalError("expected BstdError.invalidData for Numbers")
    } catch BstdError.invalidData {}
  }
}
