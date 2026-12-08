# TypeScript runtime

The TypeScript port uses the JavaScript implementation and declarations in
[`../javascript`](../javascript). There is one package, `@banditmoscow1337/benc`,
for both languages. The generator emits `.js` and `.d.ts` for TypeScript
targets; see the package README for installation.

`std.d.ts` is generated from `std/javascript/std.js` via `node std/javascript/build.js`
and includes full declarations for `DecodeDepth`, `*WithDepth` composite decoders,
fixed-size arrays, byte arrays, and `Time`.
