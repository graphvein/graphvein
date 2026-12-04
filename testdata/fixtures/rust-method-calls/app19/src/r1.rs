// RM-1 through a configured `use` (Revision 3 probe r1): without it, the
// glob supplies `other2::Foo1`.
mod third {
    pub struct Foo1;

    impl Foo1 {
        pub fn go(&self) -> u8 {
            3
        }
    }
}

mod other2 {
    pub struct Foo1;

    impl Foo1 {
        pub fn go(&self) -> u8 {
            1
        }
    }
}

#[cfg(feature = "nope")]
use self::third::Foo1;
use self::other2::*;

pub fn call(f: &Foo1) -> u8 {
    // D: the type path reads a configured `use` (1 without `nope`).
    f.go()
}
