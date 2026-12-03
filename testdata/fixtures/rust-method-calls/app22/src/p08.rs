// Review finding K5: the same in one module.
macro_rules! mk {
    () => {
        pub fn f() -> u32 {
            1
        }
    };
}

mk!();

#[allow(unused_imports)]
use crate::p07o::*;

pub fn call() -> u32 {
    // D: the macro's `f` (1).
    f()
}
