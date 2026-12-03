// T113 Revision 2 (review finding G1): serde's `Serialize` through a local
// module's re-export, pm3's `Serialize` without serde's `derive` feature.
mod ser {
    pub use serde::Serialize;
    pub use crate::shim::*;
}
use crate::other::*;

#[derive(ser::Serialize)]
pub struct S {}

pub fn call(i: &Inner) -> u8 {
    // D: not a path naming serde directly, and the feature is not proven
    // on (8 by default, 1 with `ser`).
    i.go()
}
