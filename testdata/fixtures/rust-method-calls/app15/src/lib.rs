// T113 Revision 1 (review finding F1): an attribute macro on an enclosing
// inline module is no derive helper, though it has a helper's name. Every
// method returns its own number.
pub mod control;
pub mod modattr;
pub mod modattr_serde;
pub mod user;

#[derive(Default)]
pub struct Ra2;

impl Ra2 {
    pub fn m3(&self) -> u8 {
        31
    }
}

#[derive(Default)]
pub struct Rb2;

impl Rb2 {
    pub fn m3(&self) -> u8 {
        32
    }
}
