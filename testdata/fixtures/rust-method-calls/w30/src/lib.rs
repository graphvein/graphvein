// T109 Revision 9: a cargo configuration's [env] sets LD_PRELOAD, which the
// dynamic loader reads when a build script or rustc starts.
pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn loader_name(x: &S) -> u8 {
    serde_json::json!({ "n": 1 });
    // D: LD_PRELOAD is a name the dynamic loader reads.
    x.s()
}
