// T109 Revision 2: a derive cannot change its item; it only emits new
// items.

pub mod rm1 {
    #[derive(pm::AddRefTrait)]
    pub struct R;

    impl R {
        pub fn r(&self) -> u8 {
            1
        }
    }

    pub fn exact(x: &R) -> u8 {
        // Kept (RM-1): the inherent method comes first, whatever trait the
        // derive adds.
        x.r()
    }

    pub fn autoref(x: R) -> u8 {
        // D: RM-2 is refused in a module with a derive macro.
        x.r()
    }
}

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

    #[derive(pm::ShadowZ)]
    pub struct Marker;

    pub fn glob(v: &Z) -> u8 {
        // D: Z relies on the glob import in a module with a derive macro
        // (here it emits a struct Z).
        v.z()
    }

    pub fn make() -> Z {
        Z
    }
}
