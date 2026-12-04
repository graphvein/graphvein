// RM-2 and RM-1 through a configured inline module: without it, `std` is
// the standard library (the extern prelude).
#[cfg(feature = "nope")]
mod std {
    pub mod string {
        pub struct String;

        impl String {
            pub fn capacity(&self) -> usize {
                3
            }
        }
    }
}

pub fn call(s: std::string::String) -> usize {
    // D: the type path reads a configured module (std's capacity).
    s.capacity()
}

pub fn call_ref(s: &std::string::String) -> usize {
    // D: the same, by reference.
    s.capacity()
}
