// T113 Revision 2 (review finding G1, controls): `self::` paths and paths
// through a local module's re-export, in a package that enables clap's and
// serde's derive features (rows DF-5 and DF-4 through the module's own
// `use`).
mod cli {
    pub use clap::Parser;
    pub use serde::Serialize;
}
use clap::Parser;
use serde::Serialize;
use crate::other::*;

#[derive(self::Parser, self::Serialize)]
pub struct Cli2 {}

#[derive(cli::Parser, cli::Serialize)]
pub struct Cli3 {}

pub fn call(i: &Inner) -> u8 {
    // Kept (RM-1): the derives are clap's and serde's, each feature proven
    // on.
    i.go()
}
