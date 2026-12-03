use serde::Serialize;
use crate::other::*;
use crate::shim::*;

// Without serde's `derive` feature the `use` above imports the trait only,
// and this derive is pm3's from the glob.
#[derive(Serialize)]
pub struct S {}

pub fn call(i: &Inner) -> u8 {
    // D: the derive feature is not proven on (8 by default, 1 with `ser`).
    i.go()
}
