// T109 Revision 9: the lockfile names a git source for syn, a dependency of the listed derive's serde_derive.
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
        // D: syn is in serde_derive's locked closure and is not a crates.io package.
        x.m3()
    }
}
