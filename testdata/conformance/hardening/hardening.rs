#[path = "../model_benc.rs"]
mod model;

use std::collections::HashMap;
use std::fs;

use model::Root;

fn decode_hex(s: &str) -> Vec<u8> {
    assert!(s.len() % 2 == 0);
    (0..s.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&s[i..i + 2], 16).unwrap())
        .collect()
}

fn load_wires() -> HashMap<String, Vec<u8>> {
    let text = fs::read_to_string("wires.txt").unwrap();
    let mut map = HashMap::new();
    for line in text.lines() {
        let line = line.trim();
        if let Some((k, v)) = line.split_once('=') {
            map.insert(k.to_string(), decode_hex(v.trim()));
        }
    }
    map
}

fn main() {
    let wires = load_wires();
    let valid = &wires["valid"];

    {
        let mut rd = valid.as_slice();
        let mut d128 = benc::DecodeDepth::new(128);
        Root::unmarshal_with_depth(&mut rd, &mut d128).unwrap();
        assert!(rd.is_empty());
    }

    {
        let mut padded = vec![0xAAu8; 5];
        padded.extend_from_slice(valid);
        let init_slice = &padded[5..];
        let mut rd = init_slice;
        let mut d1 = benc::DecodeDepth::new(1);
        let err = Root::unmarshal_with_depth(&mut rd, &mut d1).unwrap_err();
        assert_eq!(err, benc::Error::DecodeLimit);
        assert_eq!(rd.len(), init_slice.len());
        assert_eq!(rd.as_ptr(), init_slice.as_ptr());
    }

    for (name, check) in [
        ("bad_utf8", "utf8"),
        ("bad_term", "term"),
        ("trunc_end", "small"),
        ("trunc_fixed", "small"),
        ("trunc_numbers", "small"),
        ("dup_key", "dup"),
        ("mid_err", "utf8"),
    ] {
        let mut padded = vec![0xAAu8; 5];
        padded.extend_from_slice(&wires[name]);
        let init_slice = &padded[5..];
        let mut rd = init_slice;
        let err = Root::unmarshal(&mut rd).unwrap_err();
        match check {
            "utf8" => assert!(matches!(err, benc::Error::InvalidUtf8(_)), "{name}: {err:?}"),
            "term" => assert_eq!(err, benc::Error::MissingTerminator, "{name}"),
            "small" => assert_eq!(err, benc::Error::BufferTooSmall, "{name}"),
            "dup" => assert_eq!(err, benc::Error::DuplicateKey, "{name}"),
            _ => unreachable!(),
        }
        assert_eq!(rd.len(), init_slice.len(), "{name} moved len");
        assert_eq!(rd.as_ptr(), init_slice.as_ptr(), "{name} moved ptr");
    }
}
