import Foundation
import Bstd

@main enum BencValue {
  static func main() throws {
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
    var fc1 = Child(); fc1.ID = 11; fc1.Text = "fc1"; fc1.Scores = [1, 2]
    var fc2 = Child(); fc2.ID = 12; fc2.Text = "fc2"; fc2.Scores = []
    v.FixedChildren = [fc1, fc2]
    v.Raw = [0, 255]
    v.EmptyRaw = []
    var ch = Child(); ch.ID = -9; ch.Text = "x"; ch.Scores = [4, 5]; v.Children = [ch]
    v.EmptyChildren = []
    v.Groups = [[0, 1]]
    v.Matrix = [[1, -2], [], [3]]
    var pointed = Child(); pointed.ID = 3; pointed.Text = "p"; pointed.Scores = [6]; v.P = pointed
    v.NilP = nil
    v.OptNums = [-10, 20]
    var mapped = Child(); mapped.ID = 4; mapped.Text = "z"; mapped.Scores = [7]; v.Dict["d"] = mapped
    v.EmptyDict = [:]
    v.MapSlices["ms"] = [-3, 7]
    var pm = Child(); pm.ID = 8; pm.Text = "pm"; pm.Scores = [9]; v.PtrMap[UInt64.max] = pm
    v.Named.value["n"] = -5
    v.When = 123456789000000123
    v.NegWhen = -1

    var wire = [UInt8](repeating: 0, count: v.size())
    var n = 0
    try v.marshal(at: &n, into: &wire)
    precondition(n == wire.count)

    n = 0
    let copy = try Root.unmarshal(at: &n, from: wire)
    precondition(n == wire.count)
    precondition(copy.S == v.S && copy.EmptyS.isEmpty && copy.Flag)
    precondition(copy.I64Min == Int64.min && copy.I64Max == Int64.max && copy.U64Max == UInt64.max)
    precondition(copy.When == v.When && copy.NegWhen == -1)
    precondition(copy.NilP == nil && copy.OptNums == [-10, 20] && copy.Matrix == [[1, -2], [], [3]])
    precondition((copy.PtrMap[UInt64.max] ?? nil)?.ID == 8)

    var again = [UInt8](repeating: 0, count: copy.size())
    n = 0
    try copy.marshal(at: &n, into: &again)
    precondition(n == again.count && again == wire)
    print("WIRE=" + wire.map { String(format: "%02x", $0) }.joined())
  }
}
