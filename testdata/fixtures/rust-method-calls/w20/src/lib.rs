// T109 Revision 7: a cargo configuration starting with a byte order mark.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the configuration's paths override makes cargo compile evillog.
    x.s()
}
