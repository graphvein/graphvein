// Review finding J2: an inner `#![cfg]` in an inherent impl body
// configures its methods (row CF-6), by path (RM-E2) and by method call
// (RM-1).
pub struct S2;

impl S2 {
    #![cfg(feature = "nope")]
    pub fn j2m() -> u32 {
        1
    }

    pub fn j2go(&self) -> u32 {
        1
    }
}

pub trait Tr2 {
    fn j2m() -> u32;
    fn j2go(&self) -> u32;
}

impl Tr2 for S2 {
    fn j2m() -> u32 {
        2
    }

    fn j2go(&self) -> u32 {
        2
    }
}

pub fn call_m2() -> u32 {
    // D: the trait method (2).
    S2::j2m()
}

pub fn call_go2(s: &S2) -> u32 {
    // D: the trait method (2).
    s.j2go()
}

pub struct U2;

impl U2 {
    #![cfg_attr(not(feature = "nope"), cfg(feature = "nope"))]
    pub fn j2m() -> u32 {
        1
    }
}

impl Tr2 for U2 {
    fn j2m() -> u32 {
        2
    }

    fn j2go(&self) -> u32 {
        2
    }
}

pub fn call_u2() -> u32 {
    // D: the trait method (2).
    U2::j2m()
}
