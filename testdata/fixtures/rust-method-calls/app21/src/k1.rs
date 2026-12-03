// Review finding K1: a trait is in scope only through unconfigured items,
// `use` declarations and globs, and a derived standard trait that
// declares the name is a candidate too.
mod a {
    pub trait TrK1 {
        fn default() -> Self;
    }

    impl TrK1 for super::S1 {
        fn default() -> Self {
            super::S1(1)
        }
    }

    impl TrK1 for super::G1 {
        fn default() -> Self {
            super::G1(1)
        }
    }

    pub trait TrK1c {
        fn clone(_s: &Self) -> u32;
    }

    impl TrK1c for super::C1 {
        fn clone(_s: &Self) -> u32 {
            1
        }
    }

    pub trait TrK1k {
        fn k1keep() -> u32;
    }

    impl TrK1k for super::P1 {
        fn k1keep() -> u32 {
            1
        }
    }
}

#[derive(Default)]
pub struct S1(pub u32);

#[cfg(feature = "nope")]
#[allow(unused_imports)]
use a::TrK1;

pub fn call() -> u32 {
    // D: the configured `use` is off; the derived `Default` answers (10).
    S1::default().0 + 10
}

#[derive(Default)]
pub struct G1(pub u32);

pub mod g {
    #[cfg(feature = "nope")]
    #[allow(unused_imports)]
    use super::a::*;

    pub fn call() -> u32 {
        // D: the configured glob is off; the derived `Default` answers
        // (10).
        super::G1::default().0 + 10
    }
}

#[derive(Clone)]
pub struct C1;

pub mod c {
    #[cfg(feature = "nope")]
    #[allow(unused_imports)]
    use super::a::TrK1c as _;

    pub fn call() -> u32 {
        // D: the derived `Clone` answers (10).
        let v = super::C1::clone(&super::C1);
        if std::any::type_name_of_val(&v).ends_with("C1") {
            10
        } else {
            1
        }
    }
}

pub struct P1;

use a::TrK1k;

pub fn kept() -> u32 {
    // RM-E2: `TrK1k` is in scope through an unconfigured `use` (1).
    P1::k1keep()
}
