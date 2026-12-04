use clap::Parser;
use crate::other::*;
use crate::shim::*;

// Without clap's `derive` feature the `use` above imports the trait only,
// and this derive is pm3's from the glob: it emits an `Inner` that shadows
// the glob-imported one.
#[derive(Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the derive feature is not proven on (9 by default, 1 with `cli`).
    i.go()
}
