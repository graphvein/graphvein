// A crate-local macro of a reviewed name shadows log's (textual scope).
macro_rules! trace {
    ($($t:tt)*) => {};
}

pub struct Ml;

impl Ml {
    pub fn ml(&self) -> u8 {
        53
    }
}

pub fn shadowed(x: &Ml) -> u8 {
    trace!("start");
    // D: a `macro_rules!` of the crate is named trace.
    x.ml()
}
