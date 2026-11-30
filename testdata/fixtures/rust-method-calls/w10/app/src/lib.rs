// T109 Revision 4: cargo's workspace search past this package (see the
// manifests above it) is not modelled, so its lockfile is not known.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: no lockfile is known (cargo uses the workspace root's, which
    // patches log with a path package whose info binds x again).
    x.s()
}
