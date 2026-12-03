// T113 Revision 7: review finding K7, registry variant. `k7b` is the
// crates.io crate of that name, not the scanned package `k7b` (not built:
// the fixture has no registry crate `k7b`).
pub fn call() -> u32 {
    // D: an external crate.
    k7b::f()
}
