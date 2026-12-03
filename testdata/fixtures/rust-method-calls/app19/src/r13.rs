// RM-1 through a configured glob import: without it, `String` is the
// standard library's (the prelude).
mod third13 {
    pub struct String;

    impl String {
        pub fn capacity(&self) -> usize {
            3
        }
    }
}

#[cfg(feature = "nope")]
use self::third13::*;

pub fn call(s: &String) -> usize {
    // D: the type path reads a configured glob (std's capacity).
    s.capacity()
}
