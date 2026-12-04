// T113 Revision 5: path calls (rows RM-E1 and RM-E2) through configured
// code. Every function returns its own number; `nope` is off.

// Row CF-1: a configured `use` next to a glob supplying the name.
pub mod e1 {
    mod a {
        pub fn f() -> u8 {
            3
        }
    }

    mod b {
        pub fn f() -> u8 {
            1
        }
    }

    #[cfg(feature = "nope")]
    use self::a::f;
    use self::b::*;

    pub fn call() -> u8 {
        // D: the path reads a configured `use` (b's `f`, 1).
        f()
    }
}

// Row CF-2: a configured glob supplying a prelude name.
pub mod e2 {
    mod a {
        pub fn drop(_: u8) -> u8 {
            3
        }
    }

    #[cfg(feature = "nope")]
    use self::a::*;

    pub fn call() {
        // D: the path reads a configured glob (the prelude's `drop`).
        drop(5u8)
    }
}

// Row CF-4: a configured inline module shadowing the extern prelude.
pub mod e4 {
    #[cfg(feature = "nope")]
    mod std {
        pub mod mem {
            pub fn drop(_: u8) -> u8 {
                3
            }
        }
    }

    pub fn call() {
        // D: the path enters a configured module (the standard library's
        // `drop`).
        std::mem::drop(5u8)
    }
}

// Row CF-6: a configured inherent method next to a trait method of the
// name, by path (RM-E2) and through `self` (RM-E1).
pub mod e6 {
    pub trait Go {
        fn g(&self) -> u8;
    }

    pub struct Foo;

    impl Go for Foo {
        fn g(&self) -> u8 {
            1
        }
    }

    impl Foo {
        #[cfg(feature = "nope")]
        pub fn g(&self) -> u8 {
            3
        }

        pub fn via_self(&self) -> u8 {
            // D: RM-E1 reads a configured method (the trait's, 1).
            self.g()
        }

        pub fn kept(&self) -> u8 {
            4
        }
    }

    pub fn call(f: &Foo) -> u8 {
        // D: the path reads a configured method (the trait's, 1).
        Foo::g(f)
    }

    pub fn control(f: &Foo) -> u8 {
        // Kept (RM-E2): no cfg on the way (4).
        Foo::kept(f)
    }
}

// Row CF-6: a configured method of a trait impl overriding a provided
// method.
pub mod e6t {
    pub trait Go {
        fn g(&self) -> u8 {
            1
        }
    }

    pub struct Foo;

    impl Go for Foo {
        #[cfg(feature = "nope")]
        fn g(&self) -> u8 {
            3
        }
    }

    pub fn call(f: &Foo) -> u8 {
        // D: the path reads a configured trait impl method (the provided
        // method, 1).
        Foo::g(f)
    }
}

// Row CF-7: an inherent impl in a configured module next to a trait
// method of the name.
pub mod e7 {
    pub trait Go {
        fn g(&self) -> u8;
    }

    pub struct Foo;

    impl Go for Foo {
        fn g(&self) -> u8 {
            1
        }
    }

    #[cfg(feature = "nope")]
    mod imp {
        impl super::Foo {
            pub fn g(&self) -> u8 {
                3
            }
        }
    }

    pub fn call(f: &Foo) -> u8 {
        // D: the impl lies in a configured module (the trait's, 1).
        Foo::g(f)
    }
}

// Row CF-10: a configured module enclosing the call.
#[cfg(test)]
mod tests {
    fn helper() -> u8 {
        5
    }

    pub fn inside() -> u8 {
        // Kept (RM-E2): the configured module encloses the call (5).
        helper()
    }

    #[test]
    fn values() {
        assert_eq!(inside(), 5);
        assert_eq!(super::e1::call(), 1);
        assert_eq!(super::e6::call(&super::e6::Foo), 1);
        assert_eq!(super::e6::Foo.via_self(), 1);
        assert_eq!(super::e6::control(&super::e6::Foo), 4);
        assert_eq!(super::e6t::call(&super::e6t::Foo), 1);
        assert_eq!(super::e7::call(&super::e7::Foo), 1);
        super::e2::call();
        super::e4::call();
        super::p2_call();
    }
}

// Row CF-5 (p2.rs): a module file starting with `#![cfg]`.
pub fn p2_call() {
    crate::p2::call()
}
