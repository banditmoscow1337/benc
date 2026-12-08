# Benc for Python

Install the runtime from this repository with `python -m pip install ./std/python`.
Generated Python output imports the `bstd` module supplied by this package.
Wire format and supported declarations are documented in the repository's
`spec/` directory. Package version 2.0.0 implements wire v1.

The `bstd` module enforces wire-v1 resource budgets (`MAX_DECODE_BYTES = 64 MiB`,
`MAX_DECODE_ELEMENTS = 1,048,576`, `MAX_DECODE_DEPTH = 128`), callback forward-progress
verification, fixed-size array/byte-array helpers (`size_array`, `marshal_array`,
`unmarshal_array`, `skip_array`, `size_byte_array`, `marshal_byte_array`,
`unmarshal_byte_array`, `skip_byte_array`), and per-operation `DecodeDepth` /
`new_decode_depth` with `*_with_depth` composite decoders.
