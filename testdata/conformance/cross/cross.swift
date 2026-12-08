import Foundation
import Bstd

private func mkChild(_ id: Int64, _ text: String, _ scores: [UInt8]) -> Child {
  var c = Child()
  c.ID = id
  c.Text = text
  c.Scores = scores
  return c
}

private func makeRoot() -> Root {
  var v = Root()
  v.S = "A\0B"
  v.EmptyS = ""
  v.Flag = true
  v.I = -7
  v.U = 300
  v.PtrVal = 9001
  v.I8 = -42
  v.I16 = -1234
  v.I32 = -123456
  v.I64Min = Int64.min
  v.I64Max = Int64.max
  v.Count = 201
  v.U16 = 65000
  v.U32 = 4000000000
  v.U64Max = UInt64.max
  v.F32 = Float(-12.5)
  v.F64 = 12345.625
  v.R = 1071
  v.Fixed = [1, 2, 3]
  v.Numbers = [-2, 5]
  v.FixedChildren = [mkChild(11, "fc1", [1, 2]), mkChild(12, "fc2", [])]
  v.Raw = [0, 255]
  v.EmptyRaw = []
  v.Children = [mkChild(-9, "x", [4, 5])]
  v.EmptyChildren = []
  v.Groups = [[0, 1]]
  v.Matrix = [[1, -2], [], [3]]
  v.P = mkChild(3, "p", [6])
  v.NilP = nil
  v.OptNums = [-10, 20]
  v.Dict["alpha"] = mkChild(101, "a\0" + "1", [1, 2])
  v.Dict["beta"] = mkChild(-202, "", [])
  v.Dict["gamma"] = mkChild(303, "\u{043f}\u{0440}\u{0438}\u{0432}\u{0435}\u{0442}", [255])
  v.EmptyDict = [:]
  v.MapSlices["k1"] = [-3, 0, 7]
  v.MapSlices["k2"] = []
  v.PtrMap.updateValue(nil, forKey: 0)
  v.PtrMap[UInt64.max] = mkChild(8, "pm", [9])
  v.Named.value["n1"] = -5
  v.Named.value["n2"] = 42
  v.When = 123456789000000123
  v.NegWhen = -1
  return v
}

private func checkChild(_ want: Child?, _ got: Child?) {
  precondition((want == nil) == (got == nil))
  if let w = want, let g = got {
    precondition(w.ID == g.ID && w.Text == g.Text && w.Scores == g.Scores)
  }
}

private func verify(_ want: Root, _ got: Root) {
  precondition(
    got.S == want.S && got.EmptyS == want.EmptyS && got.Flag == want.Flag &&
    got.I == want.I && got.U == want.U && got.PtrVal == want.PtrVal &&
    got.I8 == want.I8 && got.I16 == want.I16 && got.I32 == want.I32 &&
    got.I64Min == want.I64Min && got.I64Max == want.I64Max &&
    got.Count == want.Count && got.U16 == want.U16 && got.U32 == want.U32 &&
    got.U64Max == want.U64Max && got.F32 == want.F32 && got.F64 == want.F64 &&
    got.R == want.R
  )
  precondition(got.Fixed == want.Fixed && got.Numbers == want.Numbers)
  precondition(got.FixedChildren.count == want.FixedChildren.count)
  for i in want.FixedChildren.indices { checkChild(want.FixedChildren[i], got.FixedChildren[i]) }
  precondition(got.Raw == want.Raw && got.EmptyRaw == want.EmptyRaw)
  precondition(got.Children.count == want.Children.count && got.EmptyChildren.isEmpty)
  for i in want.Children.indices { checkChild(want.Children[i], got.Children[i]) }
  precondition(got.Groups == want.Groups && got.Matrix == want.Matrix)
  checkChild(want.P, got.P)
  checkChild(want.NilP, got.NilP)
  precondition(got.OptNums == want.OptNums)
  precondition(got.Dict.count == want.Dict.count && got.EmptyDict.isEmpty)
  for (k, v) in want.Dict { checkChild(v, got.Dict[k]) }
  precondition(got.MapSlices == want.MapSlices)
  precondition(got.PtrMap.count == want.PtrMap.count)
  for (k, v) in want.PtrMap {
    precondition(got.PtrMap.keys.contains(k))
    checkChild(v, got.PtrMap[k]!)
  }
  precondition(got.Named.value == want.Named.value && got.When == want.When && got.NegWhen == want.NegWhen)
}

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

@main enum BencCross {
  static func main() throws {
    let want = makeRoot()
    let mode = ProcessInfo.processInfo.environment["BENC_CROSS_MODE"] ?? ""
    if mode == "encode" {
      var wire = [UInt8](repeating: 0, count: want.size())
      var n = 0
      try want.marshal(at: &n, into: &wire)
      precondition(n == wire.count)
      print("WIRE=" + wire.map { String(format: "%02x", $0) }.joined())
      return
    }
    precondition(mode == "decode")
    let text = try String(contentsOfFile: "wires.txt", encoding: .utf8)
    for rawLine in text.split(whereSeparator: \.isNewline) {
      guard let eq = rawLine.firstIndex(of: "=") else { continue }
      let hex = String(rawLine[rawLine.index(after: eq)...]).trimmingCharacters(in: .whitespaces)
      let wire = parseHex(hex)
      var n = 0
      let got = try Root.unmarshal(at: &n, from: wire)
      precondition(n == wire.count)
      verify(want, got)
    }
  }
}
