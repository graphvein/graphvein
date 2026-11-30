#[allow(unused_imports)]
use insta::*;

pub struct S8;

impl S8 {
    pub fn s8(&self) -> u8 {
        8
    }
}

pub fn macro_use_glob(x: &S8) -> u8 {
    debug!("start");
    // D: the glob of insta (locked 1.48.0, not a version read) may shadow
    // the macro_use prelude.
    x.s8()
}
