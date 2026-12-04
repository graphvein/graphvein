// T113 Revision 2 (review finding G2): the entry `x` inherits the
// workspace's `x`, the local crate fakeclap. Cargo ignores the member's
// `package` and `git` keys there ("unused manifest key"), so `x` is
// fakeclap, and clap (a target-specific entry) has its `derive` feature
// only under this package's feature `cli`. Every method returns its own
// number.
pub mod bare;
pub mod other;
pub mod path;
pub mod shim;
