// The `use` binding the macro name is configured out: `info!` is evil's
// from the glob, which binds its argument again.
#[cfg(feature = "nope")]
use log::info;
use evil::*;

pub struct Mm;

impl Mm {
    pub fn u(&self) -> u8 {
        1
    }
}

pub fn call(x: &Mm) -> u8 {
    info!(x);
    // D: the `use` binding `info` carries a cfg (99 without `nope`).
    x.u()
}
