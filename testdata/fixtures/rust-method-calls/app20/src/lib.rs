// T113 Revision 6: resolution by candidates (review findings J1 to J3 and
// J5 to J7, and variants). The feature `nope` is off by default; every
// function returns its own number, and each comment names what rustc 1.97
// calls without `nope`.
#[cfg(feature = "nope")]
extern crate j5a as j5b;
extern crate j5a as j5c;

pub mod j1;
pub mod j2;
pub mod j3;
pub mod j5;
pub mod j6;
pub mod j7;
pub mod x1;

pub fn call_j5b() -> u32 {
    // D: the root's configured alias may replace `j5b` (j5b's 2; with
    // `nope` j5a's 1).
    j5b::f()
}

pub fn call_j5c() -> u32 {
    // D: the alias replaces the dependency `j5c` (j5a's 1).
    j5c::f()
}

pub fn call_j5a() -> u32 {
    // RM-E2: no alias binds `j5a` (1).
    j5a::f()
}
