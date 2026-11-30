// T109 Revision 4: `derive` exported by a `#[macro_use]` crate.
#[macro_use]
extern crate pm3;

// pm3's `derive` attribute turns Ra2 into Rb2.
pub struct Ra2;

impl Ra2 {
    pub fn m3(&self) -> u8 {
        81
    }
}

pub struct Rb2;

impl Rb2 {
    pub fn m3(&self) -> u8 {
        82
    }
}

#[derive(Clone)]
pub struct T5 {
    pub f: &'static Ra2,
}

pub fn field(t: &T5) -> u8 {
    // D: derive may be pm3's attribute (it is: the field becomes an Rb2).
    t.f.m3()
}

pub fn make() -> T5 {
    T5 { f: &Rb2 }
}
