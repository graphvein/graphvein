// A configured module `cli`: without it, the glob of `alt` supplies a
// module `cli` re-exporting pm3's `Parser`.
#[cfg(feature = "nope")]
mod cli {
    pub use clap::Parser;
}
use crate::alt::*;
use crate::other::*;

#[derive(cli::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the derive path reads a configured module (9 without `nope`).
    i.go()
}
