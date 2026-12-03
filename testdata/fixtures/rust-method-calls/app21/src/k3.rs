// Review finding K3: `Type::m` takes a trait method only when no inherent
// candidate the scan does not see can exist (an impl on an alias of the
// type, an impl in a function body; the macro forms are in `app22`).
pub trait TrK3 {
    fn k3m() -> u32;
}

pub struct A3;

pub type AliasA3 = A3;

impl AliasA3 {
    pub fn k3m() -> u32 {
        1
    }
}

impl TrK3 for A3 {
    fn k3m() -> u32 {
        2
    }
}

pub fn call_alias() -> u32 {
    // D: the inherent `k3m` of the impl on the alias (1).
    A3::k3m()
}

pub struct B3;

impl TrK3 for B3 {
    fn k3m() -> u32 {
        2
    }
}

#[allow(dead_code)]
fn hidden() {
    impl B3 {
        pub fn k3m() -> u32 {
            1
        }
    }
}

pub fn call_body() -> u32 {
    // D: the inherent `k3m` of the impl in a function body (1).
    B3::k3m()
}

pub struct C3;

impl TrK3 for C3 {
    fn k3m() -> u32 {
        2
    }
}

pub fn kept() -> u32 {
    // RM-E2: no inherent candidate (2).
    C3::k3m()
}
