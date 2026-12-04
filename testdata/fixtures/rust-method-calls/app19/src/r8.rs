// RM-T6 through a configured function: without it, the glob supplies
// `other8::make`, which returns another type.
mod other8 {
    pub struct Bar8;

    impl Bar8 {
        pub fn go(self) -> u8 {
            1
        }
    }

    pub fn make() -> Bar8 {
        Bar8
    }
}

pub struct Foo8;

impl Foo8 {
    pub fn go(self) -> u8 {
        3
    }
}

#[cfg(feature = "nope")]
pub fn make() -> Foo8 {
    Foo8
}

use self::other8::*;

pub fn call() -> u8 {
    // D: the path call reads a configured item (1 without `nope`).
    make().go()
}
