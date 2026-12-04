use crate::other::*;

// `x` is fakeclap: this is fakeclap's `Parser`, not clap's.
#[derive(x::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: an unlisted derive keeps the glob rule (7).
    i.go()
}
