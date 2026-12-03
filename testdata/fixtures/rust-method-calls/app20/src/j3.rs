// Review finding J3: an inner `#![cfg]` in a trait impl body configures
// its methods (row CF-6); a blanket impl supplies the name.
pub struct S3;

pub trait TrA3 {
    fn j3m() -> u32;
}

impl TrA3 for S3 {
    #![cfg(feature = "nope")]
    fn j3m() -> u32 {
        1
    }
}

mod b {
    pub trait TrB3 {
        fn j3m() -> u32;
    }

    impl<T> TrB3 for T {
        fn j3m() -> u32 {
            2
        }
    }
}

use b::TrB3;

pub fn call() -> u32 {
    // D: the blanket impl's method (2; with `nope` ambiguous, E0034).
    S3::j3m()
}

pub struct V3;

pub trait Go3 {
    fn j3g() -> u32 {
        2
    }
}

impl Go3 for V3 {
    fn j3g() -> u32 {
        #![cfg(feature = "nope")]
        1
    }
}

pub fn call_v3() -> u32 {
    // D: the trait's provided method (2).
    V3::j3g()
}
