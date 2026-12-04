// The derive path's module re-exports clap's `Parser` under a cfg, next to
// a glob supplying pm3's.
mod cli {
    #[cfg(feature = "nope")]
    pub use clap::Parser;
    pub use crate::shim::*;
}
use crate::other::*;

#[derive(cli::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the resolution reads a configured `use` (9 without `nope`).
    i.go()
}
