// T113 Revision 7: review finding K2. A `no_std` crate has the core
// prelude, whose traits do not include `ToOwned`, and a module under
// `no_implicit_prelude` has no prelude at all. `ext21` (a crates.io
// dependency, not scanned) declares `TrB` with a blanket impl for every
// type whose `to_owned` and `default` return 2.
#![no_std]
extern crate alloc;

use ext21::TrB;

pub mod np;

pub struct S;

impl alloc::borrow::ToOwned for S {
    type Owned = S;

    fn to_owned(&self) -> S {
        S
    }
}

pub fn call() -> u32 {
    // D: `ToOwned` is not in scope in a `no_std` crate; `TrB` answers (2).
    S::to_owned(&S)
}

#[no_implicit_prelude]
pub mod np2 {
    use ::ext21::TrB;

    pub struct D2;

    impl ::core::default::Default for D2 {
        fn default() -> D2 {
            D2
        }
    }

    pub fn call() -> u32 {
        // D: no prelude under `no_implicit_prelude` (2).
        D2::default()
    }

    pub mod inner {
        use ::ext21::TrB;

        pub struct D3;

        impl ::core::default::Default for D3 {
            fn default() -> D3 {
                D3
            }
        }

        pub fn call() -> u32 {
            // D: nor in a module inside one (2).
            D3::default()
        }
    }
}
