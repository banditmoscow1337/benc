#[path = "../model_benc.rs"]
mod model;

use std::env;
use std::fs;

use model::{Child, Labels, Root};

fn mk_child(id: i64, text: &str, scores: Vec<u8>) -> Child {
    Child { ID: id, Text: text.to_string(), Scores: scores }
}

fn make_root() -> Root {
    let mut v = Root::default();
    v.S = "A\0B".into();
    v.EmptyS = String::new();
    v.Flag = true;
    v.I = -7;
    v.U = 300;
    v.PtrVal = 9001;
    v.I8 = -42;
    v.I16 = -1234;
    v.I32 = -123456;
    v.I64Min = i64::MIN;
    v.I64Max = i64::MAX;
    v.Count = 201;
    v.U16 = 65000;
    v.U32 = 4_000_000_000;
    v.U64Max = u64::MAX;
    v.F32 = -12.5;
    v.F64 = 12345.625;
    v.R = 1071;
    v.Fixed = [1, 2, 3];
    v.Numbers = [-2, 5];
    v.FixedChildren = [mk_child(11, "fc1", vec![1, 2]), mk_child(12, "fc2", vec![])];
    v.Raw = vec![0, 255];
    v.EmptyRaw = vec![];
    v.Children = vec![mk_child(-9, "x", vec![4, 5])];
    v.EmptyChildren = vec![];
    v.Groups = vec![vec![0, 1]];
    v.Matrix = vec![vec![1, -2], vec![], vec![3]];
    v.P = Some(mk_child(3, "p", vec![6]));
    v.NilP = None;
    v.OptNums = Some([-10, 20]);
    v.Dict.insert("alpha".into(), mk_child(101, "a\01", vec![1, 2]));
    v.Dict.insert("beta".into(), mk_child(-202, "", vec![]));
    v.Dict.insert("gamma".into(), mk_child(303, "\u{043f}\u{0440}\u{0438}\u{0432}\u{0435}\u{0442}", vec![255]));
    v.EmptyDict.clear();
    v.MapSlices.insert("k1".into(), vec![-3, 0, 7]);
    v.MapSlices.insert("k2".into(), vec![]);
    v.PtrMap.insert(0, None);
    v.PtrMap.insert(u64::MAX, Some(mk_child(8, "pm", vec![9])));
    v.Named = Labels(Default::default());
    v.Named.0.insert("n1".into(), -5);
    v.Named.0.insert("n2".into(), 42);
    v.When = chrono::DateTime::from_timestamp_nanos(123456789000000123);
    v.NegWhen = chrono::DateTime::from_timestamp_nanos(-1);
    v
}

fn decode_hex(s: &str) -> Vec<u8> {
    (0..s.len())
        .step_by(2)
        .map(|i| u8::from_str_radix(&s[i..i + 2], 16).unwrap())
        .collect()
}

fn main() {
    let want = make_root();
    match env::var("BENC_CROSS_MODE").unwrap().as_str() {
        "encode" => {
            let mut wire = vec![0; want.size()];
            let mut w = wire.as_mut_slice();
            want.marshal(&mut w).unwrap();
            assert!(w.is_empty());
            println!("WIRE={}", wire.iter().map(|b| format!("{b:02x}")).collect::<String>());
        }
        "decode" => {
            for line in fs::read_to_string("wires.txt").unwrap().lines() {
                let Some((producer, hex_str)) = line.trim().split_once('=') else { continue };
                let wire = decode_hex(hex_str.trim());
                let mut rd = wire.as_slice();
                let got = Root::unmarshal(&mut rd).unwrap();
                assert!(rd.is_empty(), "{producer} trailing bytes");
                assert_eq!(got, want, "{producer} mismatch");
            }
        }
        other => panic!("unknown mode {other}"),
    }
}
