// T109: an item macro declares a struct that shadows a glob-imported one.

pub mod other {
    pub struct Z;

    impl Z {
        pub fn z(&self) -> u8 {
            1
        }
    }
}

pub mod user {
    use super::other::*;

    macro_rules! make_z {
        () => {
            pub struct Z;
            impl Z {
                pub fn z(&self) -> u8 {
                    2
                }
            }
        };
    }

    make_z!();

    pub fn glob(v: &Z) -> u8 {
        // D: Z relies on the glob import in a module with an item macro.
        v.z()
    }

    pub fn make() -> Z {
        Z
    }
}

pub fn outside(v: &other::Z) -> u8 {
    // Kept (RM-1): other has no item macro.
    v.z()
}
