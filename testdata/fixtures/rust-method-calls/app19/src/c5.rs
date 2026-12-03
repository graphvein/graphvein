// Row DF-1 through a configured `use` of the defining crate.
#[cfg(feature = "nope")]
use serde_derive::Serialize;
use crate::shim::*;
use crate::other::*;

#[derive(Serialize)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the `use` binding `Serialize` carries a cfg (8 without `nope`).
    i.go()
}
