// Review finding K5: an `include!` counts as an item macro.
include!("inc/p09_inc.rs");

#[allow(unused_imports)]
use crate::p07o::*;

pub fn call() -> u32 {
    // D: the included `f` (1).
    f()
}
