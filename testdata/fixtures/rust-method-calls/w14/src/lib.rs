// T109 Revision 6: a [replace] keyed by a package ID spec.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the replacement makes cargo compile evillog.
    x.s()
}
