// T113 Revision 2 (review finding G1): serde's `Serialize` through a
// `self::` path; the `use` binds the derive only with serde's `derive`
// feature, and without it the module's `Serialize` macro is pm3's.
use serde::Serialize;
use crate::other::*;
use crate::shim::*;

#[derive(self::Serialize)]
pub struct S {}

pub fn call(i: &Inner) -> u8 {
    // D: not a path naming serde directly, and the feature is not proven
    // on (8 by default, 1 with `ser`).
    i.go()
}
