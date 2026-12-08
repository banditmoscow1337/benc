const assert = require('assert');
const fs = require('fs');
const bstd = require('./std.js');
const { Root } = require('./model_benc.js');

const wires = {};
for (const line of fs.readFileSync('wires.txt', 'utf8').trim().split(/\r?\n/)) {
  const eq = line.indexOf('=');
  if (eq === -1) continue;
  wires[line.slice(0, eq)] = new Uint8Array(Buffer.from(line.slice(eq + 1).trim(), 'hex'));
}

const valid = wires.valid;
{
  const out = new Root();
  const [n] = out.unmarshalWithDepth(0, valid, new bstd.DecodeDepth(128));
  assert.strictEqual(n, valid.length);
}

assert.throws(
  () => new Root().unmarshalWithDepth(0, valid, new bstd.DecodeDepth(1)),
  (err) => err === bstd.ErrDecodeLimit
);

for (const name of ['bad_utf8', 'bad_term', 'dup_key', 'mid_err']) {
  assert.throws(
    () => new Root().unmarshal(0, wires[name]),
    (err) => err instanceof bstd.BencError
  );
}

for (const name of ['trunc_end', 'trunc_fixed', 'trunc_numbers']) {
  assert.throws(
    () => new Root().unmarshal(0, wires[name]),
    (err) => err === bstd.ErrBufTooSmall
  );
}

{
  const r = new Root();
  r.Fixed = new Uint8Array([1, 2]);
  assert.throws(() => r.size(), RangeError);
  assert.throws(() => r.marshal(0, new Uint8Array(4096)), RangeError);
}
{
  const r = new Root();
  r.Numbers = [-2];
  assert.throws(() => r.size(), RangeError);
  assert.throws(() => r.marshal(0, new Uint8Array(4096)), RangeError);
}
