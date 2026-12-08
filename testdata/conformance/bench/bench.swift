import Foundation
import Bstd
#if canImport(Darwin)
import Darwin
#elseif canImport(Glibc)
import Glibc
#endif

private func allocBytesNow() -> UInt64 {
#if canImport(Darwin)
  var stats = malloc_statistics_t()
  malloc_zone_statistics(nil, &stats)
  return UInt64(stats.size_allocated)
#elseif canImport(Glibc)
  let info = mallinfo2()
  return UInt64(info.uordblks)
#else
  return 0
#endif
}

private func mkChild(_ id: Int64, _ text: String, _ scores: [UInt8]) -> Child {
  var c = Child(); c.ID = id; c.Text = text; c.Scores = scores; return c
}

private func measure(_ op: String, _ iters: Int, _ body: () throws -> Void) rethrows {
  for _ in 0..<500 { try body() }
  let b0 = allocBytesNow()
  let t0 = DispatchTime.now().uptimeNanoseconds
  for _ in 0..<iters { try body() }
  let t1 = DispatchTime.now().uptimeNanoseconds
  let b1 = allocBytesNow()
  let bytesDelta = b1 >= b0 ? (b1 - b0) / UInt64(iters) : 0
  let nsPerOp = Double(t1 - t0) / Double(iters)
  let allocsPerOp: Int = bytesDelta == 0 ? 0 : -1
  print(String(format: "swift %@: %.2f ns/op, %d allocs/op, %llu B/op", op, nsPerOp, allocsPerOp, bytesDelta))
}

@main enum BencBench {
  static func main() throws {
    var f = Flat()
    f.Flag = true; f.I = -7; f.U = 300; f.PtrVal = 9001
    f.I8 = -42; f.I16 = -1234; f.I32 = -123456; f.I64 = Int64.max
    f.Count = 201; f.U16 = 65000; f.U32 = 4000000000; f.U64 = UInt64.max
    f.F32 = Float(-12.5); f.F64 = 12345.625; f.R = 1071
    f.Fixed = [1, 2, 3]; f.Numbers = [-2, 5]; f.When = 123456789000000123
    var flatBuf = [UInt8](repeating: 0, count: f.size())
    do { var off = 0; try f.marshal(at: &off, into: &flatBuf) }

    var r = Root()
    r.S = "A\0B"; r.Flag = true; r.I = -7
    r.Fixed = [1, 2, 3]; r.Numbers = [-2, 5]
    r.FixedChildren = [mkChild(11, "fc1", [1, 2]), mkChild(12, "fc2", [3])]
    r.Raw = [0, 255, 42]
    r.Children = [mkChild(-9, "x", [4, 5])]
    r.Matrix = [[1, -2], [3, 4]]
    r.P = mkChild(3, "p", [6])
    r.OptNums = [-10, 20]
    r.Dict["alpha"] = mkChild(4, "z", [7])
    r.Dict["beta"] = mkChild(5, "w", [8])
    r.MapSlices["ms"] = [-3, 7]
    r.Named.value["n1"] = -5; r.Named.value["n2"] = 42
    r.When = 123456789000000123
    var rootBuf = [UInt8](repeating: 0, count: r.size())
    do { var off = 0; try r.marshal(at: &off, into: &rootBuf) }

    var sink = 0
    let depth = DecodeDepth()
    try measure("Flat.Size", 20000) { sink &+= f.size() }
    try measure("Flat.Marshal", 20000) { var n = 0; try f.marshal(at: &n, into: &flatBuf); sink &+= n }
    try measure("Flat.UnmarshalWithDepth", 10000) { var n = 0; let v = try Flat.unmarshalWithDepth(at: &n, from: flatBuf, depth: depth); sink &+= Int(truncatingIfNeeded: v.I64) }
    try measure("Root.Size", 10000) { sink &+= r.size() }
    try measure("Root.Marshal", 10000) { var n = 0; try r.marshal(at: &n, into: &rootBuf); sink &+= n }
    try measure("Root.UnmarshalWithDepth", 3000) { var n = 0; let v = try Root.unmarshalWithDepth(at: &n, from: rootBuf, depth: depth); sink &+= v.Dict.count }
    if sink == Int.min { print(sink) }
  }
}
