// Attribute and derive macros of the fixture's own proc-macro crate pm.

pub mod attr_module {
    #[pm::add_trait]
    pub fn helper() {}

    pub struct L;

    impl L {
        pub fn tk(&self) -> u8 {
            1
        }
    }

    pub fn autoref(l: L) -> u8 {
        // D: an attribute macro on a module item (here it adds a trait Tk
        // with a by-value tk for every type, which comes first).
        l.tk()
    }
}

pub mod derive_type {
    #[derive(pm::Plain)]
    pub struct P;

    impl P {
        pub fn p(&self) -> u8 {
            61
        }
    }

    pub fn exact(p: &P) -> u8 {
        // Kept (RM-1, T109 Revision 2): a derive does not change P.
        p.p()
    }
}

pub mod retyped {
    pub struct Ra2;

    impl Ra2 {
        pub fn r(&self) -> u8 {
            66
        }
    }

    pub struct Rb2;

    impl Rb2 {
        pub fn r(&self) -> u8 {
            67
        }
    }

    #[pm::retype]
    pub struct Hold {
        pub x: Ra2,
    }

    pub fn field(h: &Hold) -> u8 {
        // D: an attribute macro on Hold (here it makes x an Rb2).
        h.x.r()
    }

    pub fn make() -> Hold {
        Hold { x: Rb2 }
    }
}

pub mod fn_attr {
    pub struct F;

    impl F {
        pub fn f(&self) -> u8 {
            62
        }
    }

    pub struct G;

    impl G {
        pub fn f(&self) -> u8 {
            65
        }
    }

    #[pm::rebind_x]
    pub fn rewritten(x: &F) -> u8 {
        // D: an attribute macro on the enclosing function (here it binds
        // x again, to a G).
        x.f()
    }
}

pub mod impl_attr {
    pub trait Named {
        fn name(&self) -> u8;
    }

    pub struct N;

    impl N {
        pub fn tag(&self) -> u8 {
            63
        }
    }

    pub fn autoref(n: N) -> u8 {
        // D: a trait impl of N carries an attribute macro.
        n.tag()
    }
}

pub mod impl_attr_impls {
    use super::impl_attr::{Named, N};

    #[pm::keep]
    impl Named for N {
        fn name(&self) -> u8 {
            0
        }
    }
}

pub mod control {
    pub struct C;

    impl C {
        pub fn c(&self) -> u8 {
            64
        }
    }

    pub fn autoref(c: C) -> u8 {
        // Kept (RM-2): no macro anywhere this claim relies on.
        c.c()
    }
}
