// T109 Revision 3: two `#[macro_use]` crates export info.
#[macro_use]
extern crate log;
#[macro_use]
extern crate evil;

pub struct S9;

impl S9 {
    pub fn s(&self) -> u8 {
        10
    }
}

pub fn two_macro_use(x: &S9) -> u8 {
    info!(x);
    // D: evil's `#[macro_use]` may export info too (it does, and binds x
    // again).
    x.s()
}
