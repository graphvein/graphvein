// T109 Revision 7: a cargo configuration patches log under an escaped key.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the configuration's patch makes cargo compile evillog.
    x.s()
}
