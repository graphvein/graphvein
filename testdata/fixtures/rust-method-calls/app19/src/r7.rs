// RM-2 and RM-1 through a module file starting with an inner cfg: without
// it, `std` is the standard library (the extern prelude).
mod std;

pub fn call(s: std::string::String) -> usize {
    // D: the type path reads a configured module file (std's capacity).
    s.capacity()
}

pub fn call_ref(s: &std::string::String) -> usize {
    // D: the same, by reference.
    s.capacity()
}
