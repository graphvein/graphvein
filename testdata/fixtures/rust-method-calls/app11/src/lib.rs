// T109 Revision 3 (a crate without `#[macro_use]`): a bare macro name is
// resolved through the `use`
// declarations of the enclosing scopes only.

#[allow(unused_imports)]
use evil::*;

pub struct Rs;

impl Rs {
    pub fn s(&self) -> u8 {
        83
    }
}

#[allow(dead_code)]
fn elsewhere() {
    #[allow(unused_imports)]
    use log::info;
}

pub fn bare(x: &Rs) -> u8 {
    info!(x);
    // D: the only `use log::info` is in another function's block; this
    // info is evil's, which binds x again.
    x.s()
}

pub mod prelude_first;
