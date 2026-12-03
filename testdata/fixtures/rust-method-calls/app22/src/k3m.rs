// Review finding K3: inherent impls that a module-level `macro_rules!`
// invocation, a derive, an `include!` and a statement macro emit.
pub trait TrK3m {
    fn k3x() -> u32;
}

pub struct M3;

macro_rules! mk {
    () => {
        impl M3 {
            pub fn k3x() -> u32 {
                1
            }
        }
    };
}

mk!();

impl TrK3m for M3 {
    fn k3x() -> u32 {
        2
    }
}

pub fn call_macro() -> u32 {
    // D: the inherent `k3x` the macro emits (1).
    M3::k3x()
}

#[derive(pm::InhK3)]
pub struct D3;

impl TrK3m for D3 {
    fn k3x() -> u32 {
        2
    }
}

pub fn call_derive() -> u32 {
    // D: the inherent `k3x` pm's derive emits (1).
    D3::k3x()
}

pub struct I3;

include!("inc/k3_inc.rs");

impl TrK3m for I3 {
    fn k3x() -> u32 {
        2
    }
}

pub fn call_include() -> u32 {
    // D: the inherent `k3x` of the included impl (1).
    I3::k3x()
}

pub struct T3;

macro_rules! mk_t3 {
    () => {
        impl T3 {
            pub fn k3x() -> u32 {
                1
            }
        }
    };
}

#[allow(dead_code)]
fn hidden() {
    mk_t3!();
}

impl TrK3m for T3 {
    fn k3x() -> u32 {
        2
    }
}

pub fn call_statement() -> u32 {
    // D: the inherent `k3x` a statement macro emits in a function body
    // (1).
    T3::k3x()
}
