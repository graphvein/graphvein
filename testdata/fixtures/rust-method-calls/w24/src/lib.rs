// T109 Revision 8: a cargo configuration's [env] sets a name no read build
// script reads, nor cargo or rustc.
pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn read_scripts(x: &S) -> u8 {
    serde_json::json!({ "n": 1 });
    // Kept (RM-1): serde_json's build script reads no name [env] sets.
    x.s()
}

#[tokio::test]
async fn unread_script() {
    let x: &S = &S;
    // D: tokio has a build script that was not read.
    x.s();
}
