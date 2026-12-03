// Review finding J7: rustc skips an inherent candidate the call cannot
// access; the step refuses (RM-E2).
mod a {
    pub struct S7;

    impl S7 {
        #[allow(dead_code)]
        fn j7m() -> u32 {
            1
        }
    }
}

pub trait Tr7 {
    fn j7m() -> u32;
}

impl Tr7 for a::S7 {
    fn j7m() -> u32 {
        2
    }
}

pub fn call() -> u32 {
    // D: the private inherent method is skipped; the trait's (2).
    a::S7::j7m()
}

mod b {
    pub struct T7;

    impl T7 {
        pub(crate) fn j7n() -> u32 {
            1
        }
    }
}

pub fn kept() -> u32 {
    // RM-E2: `pub(crate)` from the same crate (1).
    b::T7::j7n()
}

mod c {
    pub struct U7;

    impl U7 {
        pub(super) fn j7o() -> u32 {
            1
        }
    }
}

pub fn restricted() -> u32 {
    // RM-E2: `pub(super)` from the parent module (1).
    c::U7::j7o()
}

pub mod d {
    pub struct W7;

    impl W7 {
        fn j7p() -> u32 {
            1
        }

        pub fn j7q() -> u32 {
            // RM-E2: a private method from its own module (1).
            W7::j7p()
        }
    }
}
