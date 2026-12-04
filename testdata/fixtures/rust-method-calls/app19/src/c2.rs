// c1 with serde's derive.
#[cfg(feature = "nope")]
use serde::Serialize;
use crate::shim::*;
use crate::other::*;

#[derive(Serialize)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the `use` binding `Serialize` carries a cfg (8 without `nope`).
    i.go()
}
