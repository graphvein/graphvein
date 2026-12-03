// Review finding K5: an item a macro expands shadows the glob.
macro_rules! mk {
    () => {
        pub fn f() -> u32 {
            1
        }
    };
}

mk!();

#[allow(unused_imports)]
pub use crate::p07o::*;
