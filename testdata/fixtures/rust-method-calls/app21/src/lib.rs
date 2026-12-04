// T113 Revision 7: review findings K1, K3 (impls on an alias and in a
// function body), K4, K6 and K8, with variants and controls. The feature
// `nope` is off by default; every function returns its own number, and
// each comment names what rustc 1.97 calls without `nope`. `ext21` is a
// crates.io dependency (not scanned): a trait `TrG` with a blanket impl
// over `T: Copy` whose `k8go` returns 2.
pub mod k1;
pub mod k3;
pub mod k4;
pub mod k6;
pub mod k8;
pub mod k8re;

pub fn call_k7a() -> u32 {
    // RM-E2: the dependency `k7a` is the path library `k7a` (1).
    k7a::f()
}
