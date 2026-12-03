// Candidate kinds the review did not write: functions of an extern block
// under an outer or inner cfg (row CF-3), and a trait under an inner cfg
// (row CF-3).
mod other {
    pub fn ef() -> u32 {
        2
    }

    pub fn eg() -> u32 {
        2
    }
}

use other::*;

#[cfg(feature = "nope")]
extern "C" {
    fn ef() -> u32;
}

extern "C" {
    #![cfg(feature = "nope")]
    fn eg() -> u32;
}

#[allow(unused_unsafe)]
pub fn call_ef() -> u32 {
    // D: the glob's `ef` (2).
    unsafe { ef() }
}

#[allow(unused_unsafe)]
pub fn call_eg() -> u32 {
    // D: the glob's `eg` (2).
    unsafe { eg() }
}

mod tb {
    #[allow(non_snake_case)]
    pub mod Tt {
        pub fn x1t() -> u32 {
            2
        }
    }
}

use tb::*;

pub trait Tt {
    #![cfg(feature = "nope")]
    fn x1t() -> u32 {
        1
    }
}

pub fn call_t() -> u32 {
    // D: the glob's module `Tt` (2).
    Tt::x1t()
}
