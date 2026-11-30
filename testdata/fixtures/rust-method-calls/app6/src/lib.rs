// T109 Revision 3: the lockfile is the workspace root's.
pub struct S6;

impl S6 {
    pub fn s6(&self) -> u8 {
        6
    }
}

pub fn stray_lock(x: &S6) -> u8 {
    insta::assert_snapshot!("a", @"a");
    // D: the workspace lockfile locks insta 1.48.0, not a version read;
    // this package's own Cargo.lock is not the one cargo uses.
    x.s6()
}
