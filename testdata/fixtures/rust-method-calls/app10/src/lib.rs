// T109 Revision 3: an attribute macro on a trait (pm's `retype` turns Ra2
// into Rb2). A crate of its own: such a trait also refuses RM-2 in its
// crate.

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

#[pm::retype]
pub trait Retyped {
    fn default_body(&self, x: &Ra2) -> u8 {
        // D: an attribute macro on the trait (here x becomes an Rb2).
        x.m3()
    }
}

impl Retyped for () {}
