// Review finding J6: a trait candidate of `Type::m` needs its trait in
// scope at the call, and no blanket impl that could supply the name.
pub struct S6;

mod a {
    pub trait TrA6 {
        fn j6m() -> u32;
    }

    impl TrA6 for super::S6 {
        fn j6m() -> u32 {
            1
        }
    }
}

mod b {
    pub trait TrB6 {
        fn j6m() -> u32;
    }

    impl<T> TrB6 for T {
        fn j6m() -> u32 {
            2
        }
    }
}

use b::TrB6;

pub fn call() -> u32 {
    // D: `TrA6` is not in scope; the blanket impl answers (2).
    S6::j6m()
}

#[derive(Default)]
pub struct N6;

mod e {
    pub trait MyDefault {
        fn default() -> u32;
    }

    impl MyDefault for super::N6 {
        fn default() -> u32 {
            1
        }
    }
}

pub fn not_in_scope() -> N6 {
    // D: `MyDefault` is not in scope; the derived `Default` answers.
    N6::default()
}

pub struct K6;

mod c {
    pub trait TrC6 {
        fn j6k() -> u32;
    }

    impl TrC6 for super::K6 {
        fn j6k() -> u32 {
            1
        }
    }
}

use c::TrC6;

pub fn kept() -> u32 {
    // RM-E2: `TrC6` is in scope (1).
    K6::j6k()
}

pub struct K7;

mod d {
    pub trait TrD6 {
        fn j6k7() -> u32;
    }

    impl TrD6 for super::K7 {
        fn j6k7() -> u32 {
            1
        }
    }
}

use d::TrD6 as _;

pub fn kept_anon() -> u32 {
    // RM-E2: `TrD6` is in scope through `as _` (1).
    K7::j6k7()
}

pub struct P6;

impl Default for P6 {
    fn default() -> P6 {
        P6
    }
}

pub fn prelude() -> P6 {
    // RM-E2: `Default` is in the prelude.
    P6::default()
}

pub struct Q6;

pub mod f {
    pub trait TrF6 {
        fn j6q1() -> u32;
        fn j6q2() -> u32;
    }
}

mod g {
    impl super::f::TrF6 for super::Q6 {
        fn j6q1() -> u32 {
            1
        }

        fn j6q2() -> u32 {
            // RM-E2: inside an impl of `TrF6`, the trait is in scope (1).
            super::Q6::j6q1() + 1
        }
    }
}

pub trait Mk6 {}

pub trait TrH6 {
    fn j6h() -> u32;
}

impl<T: Mk6> TrH6 for T {
    fn j6h() -> u32 {
        2
    }
}

pub struct H6;

impl TrH6 for H6 {
    fn j6h() -> u32 {
        1
    }
}

pub fn same_trait_blanket() -> u32 {
    // RM-E2: the blanket impl is of the same trait, which coherence keeps
    // apart from `H6`'s impl (1).
    H6::j6h()
}
