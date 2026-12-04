// T113 Revision 7: review finding K7. The dependency `k7b` is the package
// `k7a` (its `f` returns 1) and `k7a` the package `k7b` (2).
pub mod sub;

pub fn call() -> u32 {
    // D: `k7b` is the library of the package `k7a` (1).
    k7b::f()
}

pub fn call1() -> u32 {
    // D: `k7a` is the library of the package `k7b` (2).
    k7a::f()
}

pub fn call_abs() -> u32 {
    // D: the same through `::` (1).
    ::k7b::f()
}
