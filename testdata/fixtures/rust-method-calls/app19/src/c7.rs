// The path resolves through `reex`, whose `use` of clap's `Parser` is
// configured out: the glob there supplies pm3's.
use crate::reex::Parser;
use crate::other::*;

#[derive(Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the resolution reads a configured `use` (9 without `nope`).
    i.go()
}
