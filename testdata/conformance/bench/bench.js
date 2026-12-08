const assert = require('assert');
const v8 = require('v8');
const bstd = require('./std.js');
const { Child, Flat, Root } = require('./bench_model_benc.js');

const f = new Flat();
f.Flag = true; f.I = -7n; f.U = 300n; f.PtrVal = 9001n;
f.I8 = -42; f.I16 = -1234; f.I32 = -123456; f.I64 = (1n << 63n) - 1n;
f.Count = 201; f.U16 = 65000; f.U32 = 4000000000; f.U64 = (1n << 64n) - 1n;
f.F32 = -12.5; f.F64 = 12345.625; f.R = 1071;
f.Fixed = new Uint8Array([1, 2, 3]); f.Numbers = [-2, 5];
f.When = new bstd.Time(123456789000000123n);
const flatBuf = new Uint8Array(f.size());
assert.strictEqual(f.marshal(0, flatBuf), flatBuf.length);

function mkChild(id, text, scores) {
  const c = new Child(); c.ID = id; c.Text = text; c.Scores = new Uint8Array(scores); return c;
}
const r = new Root();
r.S = 'A\0B'; r.Flag = true; r.I = -7n;
r.Fixed = new Uint8Array([1, 2, 3]); r.Numbers = [-2, 5];
r.FixedChildren = [mkChild(11n, 'fc1', [1, 2]), mkChild(12n, 'fc2', [3])];
r.Raw = new Uint8Array([0, 255, 42]);
r.Children = [mkChild(-9n, 'x', [4, 5])];
r.Matrix = [[1, -2], [3, 4]];
r.P = mkChild(3n, 'p', [6]);
r.OptNums = [-10, 20];
r.Dict.set('alpha', mkChild(4n, 'z', [7]));
r.Dict.set('beta', mkChild(5n, 'w', [8]));
r.MapSlices.set('ms', [-3, 7]);
r.Named.set('n1', -5); r.Named.set('n2', 42);
r.When = new bstd.Time(123456789000000123n);
const rootBuf = new Uint8Array(r.size());
assert.strictEqual(r.marshal(0, rootBuf), rootBuf.length);

function measure(op, timeIters, allocIters, fn) {
  for (let i = 0; i < 1000; i++) fn();
  const t0 = process.hrtime.bigint();
  for (let i = 0; i < timeIters; i++) fn();
  const t1 = process.hrtime.bigint();
  const nsPerOp = Number(t1 - t0) / timeIters;

  const keep = new Array(allocIters).fill(null);
  if (typeof global.gc === 'function') global.gc();
  const h0 = v8.getHeapStatistics().used_heap_size;
  for (let i = 0; i < allocIters; i++) keep[i] = fn();
  const h1 = v8.getHeapStatistics().used_heap_size;
  keep.length = 0;
  const bytesPerOp = Math.max(0, Math.round((h1 - h0) / allocIters));
  const allocsPerOp = bytesPerOp === 0 ? 0 : -1;
  console.log(`js ${op}: ${nsPerOp.toFixed(2)} ns/op, ${allocsPerOp} allocs/op, ${bytesPerOp} B/op`);
}

const depth = new bstd.DecodeDepth();
measure('Flat.Size', 20000, 1000, () => f.size());
measure('Flat.Marshal', 20000, 1000, () => f.marshal(0, flatBuf));
measure('Flat.UnmarshalWithDepth', 10000, 1000, () => new Flat().unmarshalWithDepth(0, flatBuf, depth)[1]);
measure('Root.Size', 10000, 1000, () => r.size());
measure('Root.Marshal', 10000, 1000, () => r.marshal(0, rootBuf));
measure('Root.UnmarshalWithDepth', 3000, 500, () => new Root().unmarshalWithDepth(0, rootBuf, depth)[1]);
