#![cfg(feature = "nope")]
pub mod mem {
    pub fn drop(_: u8) -> u8 {
        3
    }
}
