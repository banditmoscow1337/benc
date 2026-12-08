import os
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
v.Dict["alpha"] = Child(ID=101, Text="a\x001", Scores=bytes([1, 2]))
v.Dict["beta"] = Child(ID=-202, Text="", Scores=bytes())
v.Dict["gamma"] = Child(ID=303, Text="\u043f\u0440\u0438\u0432\u0435\u0442", Scores=bytes([255]))
v.EmptyDict = {}
v.MapSlices["k1"] = [-3, 0, 7]
v.MapSlices["k2"] = []
v.PtrMap[0] = None
v.PtrMap[(1 << 64) - 1] = Child(ID=8, Text="pm", Scores=bytes([9]))
v.Named = Labels({"n1": -5, "n2": 42})
v.When = 123456789000000123
v.NegWhen = -1

mode = os.environ["BENC_CROSS_MODE"]
if mode == "encode":
    wire = bytearray(v.size())
    assert v.marshal(0, wire) == len(wire)
    print("WIRE=" + wire.hex())
elif mode == "decode":
    with open("wires.txt", "r", encoding="utf-8") as f:
        for line in f:
            line = line.strip()
            if "=" not in line:
                continue
            producer, hex_str = line.split("=", 1)
            wire = bytes.fromhex(hex_str)
            end, got = Root.unmarshal(0, wire)
            assert end == len(wire), producer
            assert got == v, f"{producer}: mismatch {got!r} != {v!r}"
            assert got.When == v.When and got.NegWhen == v.NegWhen
else:
    raise RuntimeError(f"unknown BENC_CROSS_MODE={mode!r}")
