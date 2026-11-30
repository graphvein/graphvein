// T109 Revision 6: a version requirement the locked version does not meet.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: cargo ignores the lock entry for log 0.4.35 (the manifest asks
    // for =0.4.36) and resolves anew, to a version not read.
    x.s()
}
