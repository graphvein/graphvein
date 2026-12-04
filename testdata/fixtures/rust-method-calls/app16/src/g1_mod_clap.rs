// T113 Revision 2 (review finding G1): a path through a local module that
// re-exports clap's `Parser`, which is the derive only with clap's
// `derive` feature; without it the module's `Parser` macro is pm3's, from
// the glob it re-exports.
mod cli {
    pub use clap::Parser;
    pub use crate::shim::*;
}
use crate::other::*;

#[derive(cli::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: not a path naming clap directly, and the feature is not proven
    // on (9 by default, 1 with `cli`).
    i.go()
}
