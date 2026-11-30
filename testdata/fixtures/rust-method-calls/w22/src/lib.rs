// T109 Revision 7: a build-dependency requirement the locked version does not meet.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: cargo unifies the build-dependency's =0.4.20 with the normal
    // dependency and resolves anew, to a version not read.
    x.s()
}
