// T109 Revision 7: the manifest patches log under an escaped key; the lockfile is stale.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the manifest's patch makes cargo compile evillog.
    x.s()
}
