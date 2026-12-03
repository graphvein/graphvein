// T113 Revision 1 (review finding F2): `use clap::Parser` and `use
// serde::Serialize` bind the derive only with the crate's derive feature,
// which this package enables only under its own features `cli` and `ser`.
// Every method returns its own number.
pub mod df1;
pub mod f2_clap;
pub mod f2_serde;
pub mod g1_direct;
pub mod g1_mod_clap;
pub mod g1_mod_serde;
pub mod g1_self_clap;
pub mod g1_self_serde;
pub mod other;
pub mod shim;
