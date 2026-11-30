// T109 Revision 9: a manifest patches unicode-ident under another key (`package`), with a stale lockfile that still names crates.io's.
pub mod types {
    pub struct Ra2;

    impl Ra2 {
        pub fn m3(&self) -> u8 {
            81
        }
    }
}

pub struct Rb2;

impl Rb2 {
    pub fn m3(&self) -> u8 {
        82
    }
}

pub mod m {
    use crate::types::*;

    #[derive(serde::Serialize)]
    pub struct T;

    pub fn f(x: &Ra2) -> u8 {
        // D: unicode-ident is in serde_derive's locked closure and a patch names it.
        x.m3()
    }
}
