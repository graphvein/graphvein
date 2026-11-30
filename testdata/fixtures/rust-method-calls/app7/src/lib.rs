// T109 Revision 3: the locked log is a git package, not the crates.io one.
use log::info;

pub struct S7;

impl S7 {
    pub fn u(&self) -> u8 {
        7
    }
}

pub fn path_log(x: &S7) -> u8 {
    info!("{:p}", x);
    // D: the locked log is a git package, not the crates.io one.
    x.u()
}
