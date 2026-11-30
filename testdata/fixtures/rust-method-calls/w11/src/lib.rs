// T109 Revision 5: a cargo configuration overrides log with a local path.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the configuration's paths override makes cargo compile evillog,
    // whose info binds x again.
    x.s()
}
