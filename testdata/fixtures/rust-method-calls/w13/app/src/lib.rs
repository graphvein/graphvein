// T109 Revision 5: the workspace root patches log; its lockfile is stale.
use log::info;

pub struct S;

impl S {
    pub fn s(&self) -> u8 {
        1
    }
}

pub fn f(x: &S) -> u8 {
    info!(x);
    // D: the manifest's patch of log makes cargo compile evillog (it
    // updates the stale lockfile first), whose info binds x again.
    x.s()
}
