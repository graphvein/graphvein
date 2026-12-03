// A configured inherent method: without it, the call reaches the trait
// method.
pub trait Go9 {
    fn g9(&self) -> u8;
}

pub struct Foo9;

impl Go9 for Foo9 {
    fn g9(&self) -> u8 {
        1
    }
}

impl Foo9 {
    #[cfg(feature = "nope")]
    pub fn g9(&self) -> u8 {
        3
    }

    pub fn kept(&self) -> u8 {
        4
    }
}

pub fn call(f: &Foo9) -> u8 {
    // D: the inherent method carries a cfg (1 without `nope`).
    f.g9()
}

pub fn control(f: &Foo9) -> u8 {
    // Kept (RM-1): the method carries no cfg (4).
    f.kept()
}
