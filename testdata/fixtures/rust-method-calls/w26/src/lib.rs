// T109 Revision 9: a manifest patches proc-macro2, a dependency of the listed derive's serde_derive, with a fork that appends `use crate::Rb2 as Ra2;` to every macro output (the stand-in in pm2fork).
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
        // D: the patched proc-macro2 is in serde_derive's locked closure.
        x.m3()
    }
}
