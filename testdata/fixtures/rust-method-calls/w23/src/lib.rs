// T109 Revisions 7 and 8: a cargo configuration's [env] sets OUT_DIR,
// which anyhow's build script reads; serde_json's and log's do not.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn read_name(x: &S) -> u8 {
    anyhow::anyhow!("start");
    // D: anyhow's build script reads OUT_DIR.
    x.s()
}

pub fn other_build_script(x: &S) -> u8 {
    serde_json::json!({ "n": 1 });
    // Kept (RM-1): serde_json's build script reads no name [env] sets.
    x.s()
}

pub fn without_build_script(x: &S) -> u8 {
    info!("start");
    // Kept (RM-1): log has no build script.
    x.s()
}
