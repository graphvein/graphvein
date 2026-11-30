// T109 Revision 3: attributes on modules and traits, shadowed built-in
// names, and the glob rule through imports. pm's `retype` turns Ra2 into
// Rb2.

pub struct Ra2;

impl Ra2 {
    pub fn m3(&self) -> u8 {
        81
    }
}

pub struct Rb2;

impl Rb2 {
    pub fn m3(&self) -> u8 {
        82
    }
}

#[pm::retype]
pub mod under_attr {
    pub fn inside(x: &super::Ra2) -> u8 {
        // D: an attribute macro on the enclosing module (here x becomes an
        // Rb2).
        x.m3()
    }
}

pub mod shadowed_test {
    use pm::test;

    #[test]
    pub fn not_builtin(x: &super::Ra2) -> u8 {
        // D: `test` here is pm's attribute (x becomes an Rb2).
        x.m3()
    }
}

pub mod other {
    pub struct Foo;

    impl Foo {
        pub fn m(&self) -> u8 {
            1
        }
    }
}

pub mod parent {
    #[allow(unused_imports)]
    use super::other::*;

    #[derive(pm::MkFoo)]
    pub struct Marker;

    pub mod by_name {
        use super::Foo;

        pub fn through(x: &Foo) -> u8 {
            // D: Foo comes from the parent, which has it only through a
            // glob and has a derive macro (here it emits a Foo).
            x.m()
        }
    }

    pub mod by_glob {
        use super::*;

        pub fn through(x: &Foo) -> u8 {
            // D: the same through a glob of the parent.
            x.m()
        }
    }
}
