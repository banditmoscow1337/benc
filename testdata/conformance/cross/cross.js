const assert = require('assert');
const fs = require('fs');
const { Root, Child } = require('./model_benc.js');
const { Time } = require('./std.js');

function mkChild(id, text, scores) {
  const c = new Child();
  c.ID = id;
  c.Text = text;
  c.Scores = new Uint8Array(scores);
  return c;
}

function makeRoot() {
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
  v.FixedChildren = [mkChild(11n, 'fc1', [1, 2]), mkChild(12n, 'fc2', [])];
  v.Raw = new Uint8Array([0, 255]);
  v.EmptyRaw = new Uint8Array([]);
  v.Children = [mkChild(-9n, 'x', [4, 5])];
  v.EmptyChildren = [];
  v.Groups = [new Uint8Array([0, 1])];
  v.Matrix = [[1, -2], [], [3]];
  v.P = mkChild(3n, 'p', [6]);
  v.NilP = null;
  v.OptNums = [-10, 20];
  v.Dict.set('alpha', mkChild(101n, 'a\0' + '1', [1, 2]));
  v.Dict.set('beta', mkChild(-202n, '', []));
  v.Dict.set('gamma', mkChild(303n, '\u043f\u0440\u0438\u0432\u0435\u0442', [255]));
  v.EmptyDict = new Map();
  v.MapSlices.set('k1', [-3, 0, 7]);
  v.MapSlices.set('k2', []);
  v.PtrMap.set(0n, null);
  v.PtrMap.set((1n << 64n) - 1n, mkChild(8n, 'pm', [9]));
  v.Named.set('n1', -5);
  v.Named.set('n2', 42);
  v.When = new Time(123456789000000123n);
  v.NegWhen = new Time(-1n);
  return v;
}

function normChild(c) {
  return c === null ? null : { ID: c.ID, Text: c.Text, Scores: Array.from(c.Scores) };
}

function verify(want, got, producer) {
  assert.strictEqual(got.S, want.S, producer);
  assert.strictEqual(got.EmptyS, want.EmptyS, producer);
  assert.strictEqual(got.Flag, want.Flag, producer);
  assert.strictEqual(got.I, want.I, producer);
  assert.strictEqual(got.U, want.U, producer);
  assert.strictEqual(got.PtrVal, want.PtrVal, producer);
  assert.strictEqual(got.I8, want.I8, producer);
  assert.strictEqual(got.I16, want.I16, producer);
  assert.strictEqual(got.I32, want.I32, producer);
  assert.strictEqual(got.I64Min, want.I64Min, producer);
  assert.strictEqual(got.I64Max, want.I64Max, producer);
  assert.strictEqual(got.Count, want.Count, producer);
  assert.strictEqual(got.U16, want.U16, producer);
  assert.strictEqual(got.U32, want.U32, producer);
  assert.strictEqual(got.U64Max, want.U64Max, producer);
  assert.strictEqual(got.F32, want.F32, producer);
  assert.strictEqual(got.F64, want.F64, producer);
  assert.strictEqual(got.R, want.R, producer);
  assert.deepStrictEqual(Array.from(got.Fixed), Array.from(want.Fixed), producer);
  assert.deepStrictEqual(got.Numbers, want.Numbers, producer);
  assert.deepStrictEqual(got.FixedChildren.map(normChild), want.FixedChildren.map(normChild), producer);
  assert.deepStrictEqual(Array.from(got.Raw), Array.from(want.Raw), producer);
  assert.deepStrictEqual(Array.from(got.EmptyRaw), [], producer);
  assert.deepStrictEqual(got.Children.map(normChild), want.Children.map(normChild), producer);
  assert.deepStrictEqual(got.EmptyChildren, [], producer);
  assert.deepStrictEqual(got.Groups.map(g => Array.from(g)), want.Groups.map(g => Array.from(g)), producer);
  assert.deepStrictEqual(got.Matrix, want.Matrix, producer);
  assert.deepStrictEqual(normChild(got.P), normChild(want.P), producer);
  assert.strictEqual(got.NilP, null, producer);
  assert.deepStrictEqual(got.OptNums, want.OptNums, producer);

  assert.strictEqual(got.Dict.size, want.Dict.size, producer);
  for (const [k, v] of want.Dict) {
    assert.deepStrictEqual(normChild(got.Dict.get(k)), normChild(v), producer + ' dict ' + k);
  }
  assert.strictEqual(got.EmptyDict.size, 0, producer);

  assert.strictEqual(got.MapSlices.size, want.MapSlices.size, producer);
  for (const [k, v] of want.MapSlices) {
    assert.deepStrictEqual(got.MapSlices.get(k), v, producer + ' mapslices ' + k);
  }

  assert.strictEqual(got.PtrMap.size, want.PtrMap.size, producer);
  for (const [k, v] of want.PtrMap) {
    assert.strictEqual(got.PtrMap.has(k), true, producer + ' ptrmap has ' + k);
    assert.deepStrictEqual(normChild(got.PtrMap.get(k)), normChild(v), producer + ' ptrmap ' + k);
  }

  assert.strictEqual(got.Named.value.size, want.Named.value.size, producer);
  for (const [k, v] of want.Named.value) {
    assert.strictEqual(got.Named.get(k), v, producer + ' named ' + k);
  }
  assert.strictEqual(got.When.unixNano, want.When.unixNano, producer);
  assert.strictEqual(got.NegWhen.unixNano, want.NegWhen.unixNano, producer);
}

const want = makeRoot();
const mode = process.env.BENC_CROSS_MODE;
if (mode === 'encode') {
  const b = new Uint8Array(want.size());
  assert.strictEqual(want.marshal(0, b), b.length);
  console.log('WIRE=' + Buffer.from(b).toString('hex'));
} else if (mode === 'decode') {
  const lines = fs.readFileSync('wires.txt', 'utf8').trim().split(/\r?\n/);
  for (const line of lines) {
    const eq = line.indexOf('=');
    if (eq === -1) continue;
    const producer = line.slice(0, eq).trim();
    const buf = new Uint8Array(Buffer.from(line.slice(eq + 1).trim(), 'hex'));
    const got = new Root();
    const [n] = got.unmarshal(0, buf);
    assert.strictEqual(n, buf.length, producer);
    verify(want, got, producer);
  }
} else {
  throw new Error('unknown BENC_CROSS_MODE: ' + mode);
}
