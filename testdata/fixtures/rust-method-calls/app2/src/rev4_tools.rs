// T109 Revision 4: a tool attribute prefix names a module in scope.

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

pub mod with_rustfmt {
    pub mod rustfmt {
        pub use pm3::skip;
    }

    #[rustfmt::skip]
    pub fn f(x: &super::Ra2) -> u8 {
        // D: rustfmt here is the module above (x becomes an Rb2).
        x.m3()
    }
}

pub mod with_clippy {
    pub mod clippy {
        pub use pm3::skip;
    }

    #[clippy::skip]
    pub fn f(x: &super::Ra2) -> u8 {
        // D: clippy here is the module above (x becomes an Rb2).
        x.m3()
    }
}

pub mod tool {
    #[rustfmt::skip]
    pub fn f(x: &super::Ra2) -> u8 {
        // Kept (RM-1): no rustfmt in scope, the tool's attribute.
        x.m3()
    }
}
