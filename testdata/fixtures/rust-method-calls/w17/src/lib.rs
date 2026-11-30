// T109 Revision 6: a lock entry with a replace field.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the lock entry replaces log.
    x.s()
}
