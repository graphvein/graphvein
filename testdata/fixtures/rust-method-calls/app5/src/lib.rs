// T109 Revision 3: a standard derive name with a `#[macro_use]` crate that
// may export another derive of that name.
#[macro_use]
extern crate pm;

pub struct S5 {}

impl S5 {
    pub fn m5(&self) -> u8 {
        1
    }
}

#[derive(Clone)]
pub struct Z5;

pub fn autoref() -> u8 {
    let s = S5 {};
    // D: `Clone` may be pm's derive (it is: a by-value m5 comes first).
    s.m5()
}
