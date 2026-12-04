// Control: the `use` carries no cfg, so it shadows the glob's `Parser`.
use clap::Parser;
use crate::shim::*;
use crate::other::*;

#[derive(Parser)]
pub struct Cli {}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): clap's derive emits trait impls only (1).
    i.go()
}
