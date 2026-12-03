// The `use` binding the derive name is configured out: the derive is
// pm3's from the glob, which emits an `Inner` shadowing the glob-imported
// one.
#[cfg(feature = "nope")]
use clap::Parser;
use crate::shim::*;
use crate::other::*;

#[derive(Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the `use` binding `Parser` carries a cfg (9 without `nope`).
    i.go()
}
