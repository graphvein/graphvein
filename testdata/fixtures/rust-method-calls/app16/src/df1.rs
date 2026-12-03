// Row DF-1: a derive imported from the defining crate needs no feature.
use clap_derive::Parser;
use crate::other::*;

#[derive(Parser)]
#[command(name = "x")]
pub struct Cli2 {}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): clap_derive's Parser emits trait impls only.
    i.go()
}
