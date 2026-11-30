use crate::helpers::*;

pub struct Mg;

impl Mg {
    pub fn mg(&self) -> u8 {
        52
    }
}

pub fn bare(x: &Mg) -> u8 {
    warn!("start");
    // D: a glob import of a non-listed path may shadow the macro_use
    // prelude.
    x.mg() + helper()
}
