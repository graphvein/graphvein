// T113 Revision 2 (row DF-2): paths naming clap and serde directly. Without
// the derive features they name nothing and do not compile; with `cli` and
// `ser` they are clap's and serde's derives.
use crate::other::*;
use crate::shim::*;

#[derive(clap::Parser, ::serde::Serialize)]
pub struct Cli3 {}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): both derives are listed and emit trait impls only (1
    // with `cli` and `ser`).
    i.go()
}
