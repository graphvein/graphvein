// T109 Revision 5: a cargo configuration patches log.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the configuration's patch makes cargo compile evillog, whose info
    // binds x again.
    x.s()
}
