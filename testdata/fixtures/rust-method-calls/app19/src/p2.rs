// T113 Revision 5, row CF-5: a path call through a module file starting
// with an inner cfg: without it, `std` is the standard library.
mod std;

pub fn call() {
    // D: the path enters a configured module file (the standard
    // library's `drop`).
    std::mem::drop(5u8)
}
