#[path = "../model_benc.rs"]
mod model;

use model::{Child, Labels, Root};

fn main() {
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
    v.FixedChildren = [
        Child { ID: 11, Text: "fc1".into(), Scores: vec![1, 2] },
        Child { ID: 12, Text: "fc2".into(), Scores: vec![] },
    ];
    v.Raw = vec![0, 255];
    v.EmptyRaw = vec![];
    v.Children = vec![Child { ID: -9, Text: "x".into(), Scores: vec![4, 5] }];
    v.EmptyChildren = vec![];
    v.Groups = vec![vec![0, 1]];
    v.Matrix = vec![vec![1, -2], vec![], vec![3]];
    v.P = Some(Child { ID: 3, Text: "p".into(), Scores: vec![6] });
    v.NilP = None;
    v.OptNums = Some([-10, 20]);
    v.Dict.insert("d".into(), Child { ID: 4, Text: "z".into(), Scores: vec![7] });
    v.EmptyDict.clear();
    v.MapSlices.insert("ms".into(), vec![-3, 7]);
    v.PtrMap.insert(u64::MAX, Some(Child { ID: 8, Text: "pm".into(), Scores: vec![9] }));
    v.Named = Labels(Default::default());
    v.Named.0.insert("n".into(), -5);
    v.When = chrono::DateTime::from_timestamp_nanos(123456789000000123);
    v.NegWhen = chrono::DateTime::from_timestamp_nanos(-1);

    let mut wire = vec![0; v.size()];
    let mut writer = wire.as_mut_slice();
    v.marshal(&mut writer).unwrap();
    assert!(writer.is_empty());

    let mut reader = wire.as_slice();
    let copy = Root::unmarshal(&mut reader).unwrap();
    assert!(reader.is_empty());
    assert_eq!(copy, v);

    let mut again = vec![0; copy.size()];
    let mut second = again.as_mut_slice();
    copy.marshal(&mut second).unwrap();
    assert!(second.is_empty());
    assert_eq!(again, wire);

    println!("WIRE={}", wire.iter().map(|b| format!("{b:02x}")).collect::<String>());
}
