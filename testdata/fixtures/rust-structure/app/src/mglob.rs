//! T113 Revision 7: a name that only a glob import supplies, in a module
//! with an item macro (RS-I1, `macro_glob`; review finding K5).
pub mod user;

macro_rules! mk {
    () => {
        pub fn f() -> u32 {
            1
        }
    };
}

mk!();

pub fn h() -> u32 {
    3
}

#[allow(unused_imports)]
pub use crate::cfgfall::other::*;
