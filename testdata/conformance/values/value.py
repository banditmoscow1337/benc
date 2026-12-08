from model_benc import Child, Labels, Root

v = Root()
v.S = "A\0B"
v.EmptyS = ""
v.Flag = True
v.I = -7
v.U = 300
v.PtrVal = 9001
v.I8 = -42
v.I16 = -1234
v.I32 = -123456
v.I64Min = -(1 << 63)
v.I64Max = (1 << 63) - 1
v.Count = 201
v.U16 = 65000
v.U32 = 4000000000
v.U64Max = (1 << 64) - 1
v.F32 = -12.5
v.F64 = 12345.625
v.R = 1071
v.Fixed = bytes([1, 2, 3])
v.Numbers = [-2, 5]
v.FixedChildren = [
    Child(ID=11, Text="fc1", Scores=bytes([1, 2])),
    Child(ID=12, Text="fc2", Scores=bytes()),
]
v.Raw = bytes([0, 255])
v.EmptyRaw = bytes()
v.Children = [Child(ID=-9, Text="x", Scores=bytes([4, 5]))]
v.EmptyChildren = []
v.Groups = [bytes([0, 1])]
v.Matrix = [[1, -2], [], [3]]
v.P = Child(ID=3, Text="p", Scores=bytes([6]))
v.NilP = None
v.OptNums = [-10, 20]
v.Dict["d"] = Child(ID=4, Text="z", Scores=bytes([7]))
v.EmptyDict = {}
v.MapSlices["ms"] = [-3, 7]
v.PtrMap[(1 << 64) - 1] = Child(ID=8, Text="pm", Scores=bytes([9]))
v.Named = Labels({"n": -5})
v.When = 123456789000000123
v.NegWhen = -1

wire = bytearray(v.size())
assert v.marshal(0, wire) == len(wire)
end, copy = Root.unmarshal(0, wire)
assert end == len(wire) and copy == v and copy.When == v.When and copy.NegWhen == -1
again = bytearray(copy.size())
assert copy.marshal(0, again) == len(again) and again == wire
print(wire.hex())
