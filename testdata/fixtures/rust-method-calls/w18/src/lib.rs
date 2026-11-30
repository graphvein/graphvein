// T109 Revision 6: a cargo configuration naming a rustc wrapper.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the wrapper may compile anything.
    x.s()
}
