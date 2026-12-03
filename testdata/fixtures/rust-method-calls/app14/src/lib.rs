// T113: clap_derive 4.6.8 is locked, a version not read.
use clap::Parser;

#[derive(Parser)]
#[command(name = "u")]
pub struct U {}

impl U {
    pub fn u(&self) -> u8 {
        8
    }
}

pub fn unread(u: &U) -> u8 {
    // D: the locked clap_derive is not a version read.
    u.u()
}
