// T113 Revision 2 (review finding G1): a `self::` path reaches clap's
// `Parser` through the `use` below, which binds the derive only with clap's
// `derive` feature; without it the module's `Parser` macro is pm3's, from
// the glob.
use clap::Parser;
use crate::other::*;
use crate::shim::*;

#[derive(self::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: not a path naming clap directly, and the feature is not proven
    // on (9 by default, 1 with `cli`).
    i.go()
}
