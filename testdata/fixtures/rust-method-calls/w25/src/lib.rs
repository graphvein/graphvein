// T109 Revision 8: a cargo configuration's [env] sets a name with a prefix
// cargo or rustc read.
pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn tool_name(x: &S) -> u8 {
    serde_json::json!({ "n": 1 });
    // D: RUSTFLAGS_EXTRA starts with a prefix cargo or rustc read.
    x.s()
}
