// T109 Revision 9: the control: serde_derive's whole locked closure is crates.io, and nothing patches it.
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
        // Kept (RM-1): the closure is clean.
        x.m3()
    }
}
