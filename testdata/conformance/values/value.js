const assert = require('assert');
const { Root, Child } = require('./model_benc.js');
const { Time } = require('./std.js');

if (new Time(-1n).unixNano !== -1n || new Time(-1n).getTime() !== -1) {
  throw Error('negative nanoseconds lost');
}

const v = new Root();
v.S = 'A\0B';
v.EmptyS = '';
v.Flag = true;
v.I = -7n;
v.U = 300n;
v.PtrVal = 9001n;
v.I8 = -42;
v.I16 = -1234;
v.I32 = -123456;
v.I64Min = -(1n << 63n);
v.I64Max = (1n << 63n) - 1n;
v.Count = 201;
v.U16 = 65000;
v.U32 = 4000000000;
v.U64Max = (1n << 64n) - 1n;
v.F32 = -12.5;
v.F64 = 12345.625;
v.R = 1071;
v.Fixed = new Uint8Array([1, 2, 3]);
v.Numbers = [-2, 5];

const fc1 = new Child(); fc1.ID = 11n; fc1.Text = 'fc1'; fc1.Scores = new Uint8Array([1, 2]);
const fc2 = new Child(); fc2.ID = 12n; fc2.Text = 'fc2'; fc2.Scores = new Uint8Array([]);
v.FixedChildren = [fc1, fc2];

v.Raw = new Uint8Array([0, 255]);
v.EmptyRaw = new Uint8Array([]);

const ch = new Child(); ch.ID = -9n; ch.Text = 'x'; ch.Scores = new Uint8Array([4, 5]);
v.Children = [ch];
v.EmptyChildren = [];
v.Groups = [new Uint8Array([0, 1])];
v.Matrix = [[1, -2], [], [3]];

const pointed = new Child(); pointed.ID = 3n; pointed.Text = 'p'; pointed.Scores = new Uint8Array([6]);
v.P = pointed;
v.NilP = null;
v.OptNums = [-10, 20];

const mapped = new Child(); mapped.ID = 4n; mapped.Text = 'z'; mapped.Scores = new Uint8Array([7]);
v.Dict.set('d', mapped);
v.EmptyDict = new Map();
v.MapSlices.set('ms', [-3, 7]);

const pm = new Child(); pm.ID = 8n; pm.Text = 'pm'; pm.Scores = new Uint8Array([9]);
v.PtrMap.set((1n << 64n) - 1n, pm);

v.Named.set('n', -5);
v.When = new Time(123456789000000123n);
v.NegWhen = new Time(-1n);

const b = new Uint8Array(v.size());
assert.strictEqual(v.marshal(0, b), b.length);

const copy = new Root();
const [end] = copy.unmarshal(0, b);
assert.strictEqual(end, b.length);
assert.strictEqual(copy.S, 'A\0B');
assert.strictEqual(copy.EmptyS, '');
assert.strictEqual(copy.Flag, true);
assert.strictEqual(copy.I, -7n);
assert.strictEqual(copy.U, 300n);
assert.strictEqual(copy.PtrVal, 9001n);
assert.strictEqual(copy.I8, -42);
assert.strictEqual(copy.I16, -1234);
assert.strictEqual(copy.I32, -123456);
assert.strictEqual(copy.I64Min, v.I64Min);
assert.strictEqual(copy.I64Max, v.I64Max);
assert.strictEqual(copy.Count, 201);
assert.strictEqual(copy.U16, 65000);
assert.strictEqual(copy.U32, 4000000000);
assert.strictEqual(copy.U64Max, v.U64Max);
assert.strictEqual(copy.F32, -12.5);
assert.strictEqual(copy.F64, 12345.625);
assert.strictEqual(copy.R, 1071);
assert.deepStrictEqual(copy.FixedChildren.map(c => [c.ID, c.Text, c.Scores]), [[11n, 'fc1', new Uint8Array([1, 2])], [12n, 'fc2', new Uint8Array([])]]);
assert.deepStrictEqual(copy.Matrix, [[1, -2], [], [3]]);
assert.strictEqual(copy.NilP, null);
assert.deepStrictEqual(copy.OptNums, [-10, 20]);
assert.deepStrictEqual(copy.MapSlices.get('ms'), [-3, 7]);
assert.strictEqual(copy.PtrMap.get(v.U64Max).ID, 8n);
assert.strictEqual(copy.When.unixNano, v.When.unixNano);
assert.strictEqual(copy.NegWhen.unixNano, -1n);

const again = new Uint8Array(copy.size());
assert.strictEqual(copy.marshal(0, again), again.length);
assert.strictEqual(Buffer.from(again).equals(Buffer.from(b)), true);

console.log(Buffer.from(b).toString('hex'));
