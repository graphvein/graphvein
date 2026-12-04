// A bare macro name through a configured `#[macro_use] extern crate` (the
// function exists only with `nope`, as the crate does).
pub struct M2;

impl M2 {
    pub fn m2(&self) -> u8 {
        1
    }
}

#[cfg(feature = "nope")]
pub fn call(x: &M2) -> u8 {
    info!("x");
    // D: the `#[macro_use]` item carries a cfg.
    x.m2()
}
