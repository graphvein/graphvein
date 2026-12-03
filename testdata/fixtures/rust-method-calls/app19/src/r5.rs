// RM-2 and RM-1 through a configured `use` with no glob in the file:
// without it, `String` is the standard library's (the prelude).
mod third5 {
    pub struct String;

    impl String {
        pub fn capacity(&self) -> usize {
            3
        }
    }
}

#[cfg(feature = "nope")]
use self::third5::String;

pub fn call(s: String) -> usize {
    // D: the type path reads a configured `use` (std's capacity).
    s.capacity()
}

pub fn call_ref(s: &String) -> usize {
    // D: the same, by reference.
    s.capacity()
}
