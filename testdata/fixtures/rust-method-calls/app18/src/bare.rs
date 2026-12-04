use clap::Parser;
use crate::other::*;
use crate::shim::*;

// Without clap's `derive` feature the `use` above imports the trait only,
// and this derive is pm3's from the glob.
#[derive(Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: `x` is fakeclap, so no entry proves clap's feature (9 by default,
    // 1 with `cli`).
    i.go()
}
