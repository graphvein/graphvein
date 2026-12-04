// Two fields of one name under cfgs: the one rustc sees is `B12`.
pub struct A12;

impl A12 {
    pub fn g12(&self) -> u8 {
        3
    }
}

pub struct B12;

impl B12 {
    pub fn g12(&self) -> u8 {
        1
    }
}

pub struct S12 {
    #[cfg(not(feature = "nope"))]
    pub f: B12,
    #[cfg(feature = "nope")]
    pub f: A12,
}

pub fn call(s: &S12) -> u8 {
    // D: the field carries a cfg (1 without `nope`).
    s.f.g12()
}
