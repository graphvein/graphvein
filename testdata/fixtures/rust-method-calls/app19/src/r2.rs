// RM-1 through a configured item and impl (Revision 3 probe r2): without
// them, the glob supplies `other3::Foo2`.
mod other3 {
    pub struct Foo2;

    impl Foo2 {
        pub fn go(&self) -> u8 {
            1
        }
    }
}

#[cfg(feature = "nope")]
pub struct Foo2;

#[cfg(feature = "nope")]
impl Foo2 {
    pub fn go(&self) -> u8 {
        3
    }
}

use self::other3::*;

pub fn call(f: &Foo2) -> u8 {
    // D: the type path reads a configured item (1 without `nope`).
    f.go()
}
