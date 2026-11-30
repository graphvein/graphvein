// T109 Revision 5: indexed alone, with no workspace manifest in view.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D without `.git` at the indexed root: a workspace above may own this
    // package (and patch log); claimed (RM-1) when the root is a
    // repository root.
    x.s()
}
