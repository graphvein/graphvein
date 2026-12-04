#![no_implicit_prelude]
// Review finding K2: no prelude is in scope here.
use ::ext21::TrB;

pub struct D;

impl ::core::default::Default for D {
    fn default() -> D {
        D
    }
}

pub fn call() -> u32 {
    // D: `TrB` answers (2).
    D::default()
}
