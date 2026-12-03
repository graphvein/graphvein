// T113: clap's derives are listed derives (clap_derive 4.6.9 locked).
// Every method returns its own number.
pub mod clean;
pub mod cli;
pub mod refused;

pub struct Ra2;

impl Ra2 {
    pub fn m3(&self) -> u8 {
        31
    }
}

pub struct Rb2;

impl Rb2 {
    pub fn m3(&self) -> u8 {
        32
    }
}
