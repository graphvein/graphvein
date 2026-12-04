// Review finding J1: an inner `#![cfg]` or `#![cfg_attr]` in a function
// body configures the function (row CF-3), a method (row CF-6) and a
// return type source (row RM-T6).
mod other {
    pub fn f() -> u32 {
        2
    }

    pub fn g() -> u32 {
        2
    }
}

use other::*;

#[allow(dead_code)]
fn f() -> u32 {
    #![cfg(feature = "nope")]
    1
}

#[allow(dead_code)]
fn g() -> u32 {
    #![cfg_attr(not(feature = "nope"), cfg(feature = "nope"))]
    1
}

pub fn call_f() -> u32 {
    // D: the glob's `f` (2).
    f()
}

pub fn call_g() -> u32 {
    // D: the glob's `g` (2).
    g()
}

pub struct S1;

impl S1 {
    pub fn j1m() -> u32 {
        #![cfg(feature = "nope")]
        1
    }
}

pub trait Tr1 {
    fn j1m() -> u32;
}

impl Tr1 for S1 {
    fn j1m() -> u32 {
        2
    }
}

pub fn call_m1() -> u32 {
    // D: the trait method (2).
    S1::j1m()
}

pub struct A1;

impl A1 {
    pub fn j1a(&self) -> u32 {
        1
    }
}

pub struct B1;

impl B1 {
    pub fn j1a(&self) -> u32 {
        2
    }
}

mod mk {
    pub fn make() -> super::B1 {
        super::B1
    }
}

use mk::*;

#[allow(dead_code)]
fn make() -> A1 {
    #![cfg(feature = "nope")]
    A1
}

pub fn call_t6() -> u32 {
    // D: `make` is the glob's, which returns `B1` (2).
    make().j1a()
}
