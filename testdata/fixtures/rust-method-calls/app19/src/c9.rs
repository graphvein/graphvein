// Control: the derived item and a helper under a cfg.
use crate::other::*;

#[cfg(not(feature = "nope"))]
#[derive(clap::Parser)]
pub struct Cli {
    #[cfg_attr(feature = "nope", arg(long))]
    pub x: bool,
}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): the derive is clap's (row DF-2) on the item itself (1).
    i.go()
}
