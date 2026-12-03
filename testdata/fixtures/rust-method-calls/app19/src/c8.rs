// A module file starting with an inner cfg: without it, the glob of `alt8`
// supplies a module `cli8` re-exporting pm3's `Parser`.
mod cli8;
use crate::alt8::*;
use crate::other::*;

#[derive(cli8::Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // D: the derive path reads a configured module file (9 without `nope`).
    i.go()
}
