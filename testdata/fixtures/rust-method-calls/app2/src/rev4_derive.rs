// T109 Revision 4: `derive` itself may name another attribute macro.
use pm3::derive;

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
pub struct T6 {
    pub f: Ra2,
}

pub fn field(t: &T6) -> u8 {
    // D: this derive is pm3's attribute (here the field becomes an Rb2).
    t.f.m3()
}

pub fn make() -> T6 {
    T6 { f: Rb2 }
}
