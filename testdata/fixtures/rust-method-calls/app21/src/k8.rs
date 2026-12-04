// Review finding K8: inside an impl of a trait outside the scanned code and
// the standard library, that trait is in scope (RM-2 refuses).
#[derive(Clone, Copy)]
pub struct S8;

impl S8 {
    pub fn k8go(&self) -> u32 {
        1
    }
}

pub struct Other8;

impl ::ext21::TrG for Other8 {
    fn k8go(self) -> u32 {
        0
    }

    fn k8f(&self) -> u32 {
        let s: S8 = S8;
        // D: `TrG` is in scope; its blanket by-value `k8go` comes first
        // (2).
        s.k8go()
    }
}

pub fn call() -> u32 {
    ::ext21::TrG::k8f(&Other8)
}

pub struct Other8b;

impl crate::k8re::TrG for Other8b {
    fn k8go(self) -> u32 {
        0
    }

    fn k8f(&self) -> u32 {
        let s: S8 = S8;
        // D: the same trait through a re-export of another file (2).
        s.k8go()
    }
}

pub fn call_re() -> u32 {
    ::ext21::TrG::k8f(&Other8b)
}

pub fn kept() -> u32 {
    let s: S8 = S8;
    // RM-2: no trait of an unscanned crate is in scope (1).
    s.k8go()
}
