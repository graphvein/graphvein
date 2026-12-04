// Review finding K5: no import edge to `p07o.rs`, no call edge (1).
use crate::p07m::f;

pub fn call() -> u32 {
    f()
}

pub fn call2() -> u32 {
    // D: the macro's `f` (1).
    crate::p07m::f()
}
